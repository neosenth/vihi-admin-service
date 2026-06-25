package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
)

// CatalogUploadHandler is a same-origin upload proxy for curated catalog/banner
// images. The admin console is an internal host that can't PUT cross-origin to
// the R2 presigned URL (CORS), so the browser POSTs the (already cropped) image
// here and admin-service runs the presigned-PUT flow server-side: Initiate +
// PUT + Confirm via booking-service, returning the CDN URL. No R2 creds live in
// admin-service — it only relays bytes to the presigned URL.
type CatalogUploadHandler struct {
	service *service.Service
	booking *client.BookingClient
	http    *http.Client
}

func NewCatalogUploadHandler(svc *service.Service, booking *client.BookingClient) *CatalogUploadHandler {
	return &CatalogUploadHandler{
		service: svc,
		booking: booking,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

const maxUploadBytes = 12 << 20 // 12 MiB (cropped images are well under this)

func (h *CatalogUploadHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	auth, err := h.service.AuthenticateRequest(r.Context(), r.Header)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		writeJSONError(w, http.StatusForbidden, "insufficient role")
		return
	}

	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid upload")
		return
	}
	purpose := r.FormValue("purpose")
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 {
		writeJSONError(w, http.StatusBadRequest, "could not read file")
		return
	}
	if len(data) > maxUploadBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}
	contentType := hdr.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	ctx := r.Context()
	init, err := h.booking.StaffInitiateCatalogMediaUpload(ctx, &bookingv1.StaffInitiateCatalogMediaUploadRequest{
		Filename:    hdr.Filename,
		ContentType: contentType,
		FileSize:    int64(len(data)),
		Purpose:     purpose,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "could not initiate upload: "+err.Error())
		return
	}

	putReq, err := http.NewRequestWithContext(ctx, http.MethodPut, init.GetUploadUrl(), bytes.NewReader(data))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "upload request error")
		return
	}
	for k, v := range init.GetHeaders() {
		putReq.Header.Set(k, v)
	}
	putReq.Header.Set("Content-Type", contentType)
	putResp, err := h.http.Do(putReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "object store upload failed")
		return
	}
	defer putResp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(putResp.Body, 4096))
	if putResp.StatusCode >= 300 {
		writeJSONError(w, http.StatusBadGateway, "object store rejected the upload")
		return
	}

	conf, err := h.booking.StaffConfirmCatalogMediaUpload(ctx, &bookingv1.StaffConfirmCatalogMediaUploadRequest{
		UploadId: init.GetUploadId(),
	})
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "could not confirm upload: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"imageUrl": conf.GetImageUrl()})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
}
