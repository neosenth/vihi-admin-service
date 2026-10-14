package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/neosenth/vihi-admin-service/internal/client"
	"github.com/neosenth/vihi-admin-service/internal/config"
	"github.com/neosenth/vihi-admin-service/internal/models"
	"github.com/neosenth/vihi-admin-service/internal/service"
)

type migrationAccounts interface {
	PrepareProfessionalImport(context.Context, *client.PrepareProfessionalImportRequest) (*client.PrepareProfessionalImportResponse, error)
	GetProfessionalImport(context.Context, string) (string, error)
	LookupProfessionalImport(context.Context, string, string) (*client.ProfessionalImportAccount, error)
	SetProfessionalImportClaimPhone(context.Context, *client.SetImportClaimPhoneRequest) (*client.ProfessionalImportAccount, error)
}
type migrationAuthorization interface {
	AuthenticateRequest(context.Context, http.Header) (*service.AuthenticatedSession, error)
	RequireAny(*models.StaffMember, ...string) error
	RecordAudit(context.Context, *service.AuthenticatedSession, http.Header, service.AuditRecord) error
}

// ProfessionalMigrationHandler is the administrative boundary for the CLI.
// The downstream URLs and identity headers are selected by the server, never
// by the operator. No user login token is created or returned.
type ProfessionalMigrationHandler struct {
	service  migrationAuthorization
	accounts migrationAccounts
	internal config.InternalConfig
	http     *http.Client
}

func NewProfessionalMigrationHandler(svc *service.Service, accounts *client.UserClient, cfg config.InternalConfig) *ProfessionalMigrationHandler {
	return &ProfessionalMigrationHandler{service: svc, accounts: accounts, internal: cfg, http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Only operations needed to populate draft profiles and their media. No
// account identity, credentials, verification, availability or payments APIs.
var migrationProcedures = map[string]string{
	"/user.v1.UserService/GetMe":                     "user",
	"/user.v1.UserService/InitiateAvatarUpload":      "user",
	"/user.v1.UserService/ConfirmAvatarUpload":       "user",
	"/user.v1.UserService/BecomeProvider":            "user",
	"/user.v1.UserService/UpsertProviderProfile":     "user",
	"/user.v1.UserService/GetMyProviderProfile":      "user",
	"/user.v1.UserService/UpsertServicePackage":      "user",
	"/user.v1.UserService/ListMyServicePackages":     "user",
	"/content.v1.ContentService/CreateContentDraft":  "content",
	"/content.v1.ContentService/GetContent":          "content",
	"/content.v1.ContentService/PublishContent":      "content",
	"/video.v1.VideoService/InitiateVideoUpload":     "video",
	"/video.v1.VideoService/ConfirmVideoUpload":      "video",
	"/video.v1.VideoService/InitiateThumbnailUpload": "video",
	"/video.v1.VideoService/ConfirmThumbnailUpload":  "video",
	"/video.v1.VideoService/GetVideo":                "video",
	"/video.v1.VideoService/CancelUpload":            "video",
}

type migrationRequest struct {
	InstagramHandle string          `json:"instagramHandle"`
	RequestID       string          `json:"requestId"`
	Procedure       string          `json:"procedure"`
	Payload         json.RawMessage `json:"payload"`
}

func (h *ProfessionalMigrationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		writeJSONError(w, 405, "POST required")
		return
	}
	auth, err := h.service.AuthenticateRequest(r.Context(), r.Header)
	if err != nil {
		writeJSONError(w, 401, "staff authentication required")
		return
	}
	if err = h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		writeJSONError(w, 403, "admin role required")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<10))
	if err != nil {
		writeJSONError(w, 413, "request too large")
		return
	}
	switch r.URL.Path {
	case "/professional-migrations/account", "/professional-migrations/claim-phone":
		var in struct {
			UserID             string `json:"userId"`
			InstagramHandle    string `json:"instagramHandle"`
			ExpectedClaimPhone string `json:"expectedClaimPhone"`
			ClaimPhone         string `json:"claimPhone"`
			Reason             string `json:"reason"`
			RequestID          string `json:"requestId"`
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&in); err != nil {
			writeJSONError(w, 400, "invalid import account payload")
			return
		}
		if err = dec.Decode(new(any)); err != io.EOF {
			writeJSONError(w, 400, "single JSON value required")
			return
		}
		var account *client.ProfessionalImportAccount
		if r.URL.Path == "/professional-migrations/account" {
			account, err = h.accounts.LookupProfessionalImport(r.Context(), in.UserID, in.InstagramHandle)
		} else {
			if strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 2000 || in.RequestID == "" || len(in.RequestID) > 200 {
				writeJSONError(w, 400, "reason and request ID required")
				return
			}
			if err = h.service.RecordAudit(r.Context(), auth, r.Header, service.AuditRecord{RequestID: in.RequestID, Action: "professional_import.change_claim_phone", TargetType: "user", TargetID: in.UserID, ReasonCode: "import_claim_phone", Reason: in.Reason}); err != nil {
				writeJSONError(w, 503, "audit unavailable; claim phone unchanged")
				return
			}
			account, err = h.accounts.SetProfessionalImportClaimPhone(r.Context(), &client.SetImportClaimPhoneRequest{UserID: in.UserID, ExpectedClaimPhone: in.ExpectedClaimPhone, ClaimPhone: in.ClaimPhone, StaffID: auth.Staff.ID.String()})
		}
		if err != nil {
			writeMigrationRPCError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(account)
	case "/professional-migrations/prepare":
		msg := new(client.PrepareProfessionalImportRequest)
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(msg); err != nil {
			writeJSONError(w, 400, "invalid account preparation payload")
			return
		}
		if err = dec.Decode(new(any)); err != io.EOF {
			writeJSONError(w, 400, "single JSON value required")
			return
		}
		// Authentication determines the staff actor; a client actor is ignored.
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" || len(requestID) > 200 {
			writeJSONError(w, 400, "X-Request-ID required (max 200 characters)")
			return
		}
		msg.StaffID = auth.Staff.ID.String()
		if err = h.audit(r, auth, "prepare", msg.InstagramHandle, requestID); err != nil {
			writeJSONError(w, 503, "audit unavailable; no import performed")
			return
		}
		resp, e := h.accounts.PrepareProfessionalImport(r.Context(), msg)
		if e != nil {
			writeMigrationRPCError(w, e)
			return
		}
		data, _ := json.Marshal(resp)
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	case "/professional-migrations/rpc":
		var in migrationRequest
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&in); err != nil {
			writeJSONError(w, 400, "invalid migration request")
			return
		}
		if err = dec.Decode(new(any)); err != io.EOF {
			writeJSONError(w, 400, "single JSON value required")
			return
		}
		target, allowed := migrationProcedures[in.Procedure]
		if !allowed || len(in.RequestID) == 0 || len(in.RequestID) > 200 || len(in.Payload) == 0 || in.Payload[0] != '{' {
			writeJSONError(w, 400, "unsupported procedure or invalid request")
			return
		}
		id, e := h.accounts.GetProfessionalImport(r.Context(), in.InstagramHandle)
		if e != nil {
			writeMigrationRPCError(w, e)
			return
		}
		if !strings.HasPrefix(in.Procedure[strings.LastIndex(in.Procedure, "/")+1:], "Get") && !strings.Contains(in.Procedure, "/List") {
			if e = h.audit(r, auth, in.Procedure, in.InstagramHandle, in.RequestID); e != nil {
				writeJSONError(w, 503, "audit unavailable; no import performed")
				return
			}
		}
		base := h.internal.UserServiceBaseURL
		if target == "content" {
			base = h.internal.ContentServiceBaseURL
		}
		if target == "video" {
			base = h.internal.VideoServiceBaseURL
		}
		req, e := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(base, "/")+in.Procedure, bytes.NewReader(in.Payload))
		if e != nil {
			writeJSONError(w, 500, "invalid internal service configuration")
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-User-ID", id)
		req.Header.Set("X-User-Role", "user")
		req.Header.Set("X-Authenticated", "true")
		req.Header.Set("X-Service-Name", "vihi-admin-service")
		resp, e := h.http.Do(req)
		if e != nil {
			writeJSONError(w, 502, "downstream request failed; check migration journal before retrying")
			return
		}
		defer resp.Body.Close()
		body, e := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
		if e != nil || len(body) > 2<<20 || !json.Valid(body) {
			writeJSONError(w, 502, "invalid downstream response")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(body)
	default:
		writeJSONError(w, 404, "unknown migration operation")
	}
}

func (h *ProfessionalMigrationHandler) audit(r *http.Request, auth *service.AuthenticatedSession, action, handle, requestID string) error {
	return h.service.RecordAudit(r.Context(), auth, r.Header, service.AuditRecord{RequestID: requestID, Action: "professional_import." + action, TargetType: "instagram_profile", TargetID: handle, ReasonCode: "professional_migration", Reason: "Owner-authorized professional migration"})
}

func writeMigrationRPCError(w http.ResponseWriter, err error) {
	code := connect.CodeOf(err)
	var upstream *client.ProfessionalImportError
	if errors.As(err, &upstream) {
		switch upstream.Status {
		case 400:
			code = connect.CodeInvalidArgument
		case 404:
			code = connect.CodeNotFound
		case 409:
			code = connect.CodeAlreadyExists
		case 403:
			code = connect.CodePermissionDenied
		}
	}
	status := 502
	switch code {
	case connect.CodeInvalidArgument:
		status = 400
	case connect.CodeNotFound:
		status = 404
	case connect.CodeAlreadyExists:
		status = 409
	case connect.CodePermissionDenied:
		status = 403
	}
	// Do not expose SQL details, phone numbers or credential-bearing URLs.
	message := "migration request failed"
	if code == connect.CodeNotFound {
		message = "unclaimed import account not found (it may already be claimed)"
	}
	if code == connect.CodeAlreadyExists {
		message = "account identity conflict; existing accounts are never overwritten"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		status = 504
	}
	writeJSONError(w, status, message)
}
