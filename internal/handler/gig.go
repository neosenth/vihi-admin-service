package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	gigv1 "git.xsenth.com/neosenth/vihi-gen-go/gig/v1"
)

type GigHandler struct {
	service       *service.Service
	client        *client.GigClient
	userClient    *client.UserClient
	contentClient *client.ContentClient
	media         *MediaProxy
}

func NewGigHandler(svc *service.Service, gigClient *client.GigClient, userClient *client.UserClient, contentClient *client.ContentClient, media *MediaProxy) *GigHandler {
	return &GigHandler{service: svc, client: gigClient, userClient: userClient, contentClient: contentClient, media: media}
}

var _ adminv1connect.AdminGigServiceHandler = (*GigHandler)(nil)

func (h *GigHandler) ListGigs(ctx context.Context, req *connect.Request[adminv1.ListGigsRequest]) (*connect.Response[adminv1.ListGigsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.client.ListForReview(ctx, &gigv1.ListGigsForReviewRequest{
		UserId:     req.Msg.GetUserId(),
		Status:     adminGigStatusToGigOptional(req.Msg.GetStatus()),
		Query:      req.Msg.GetQuery(),
		Pagination: req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	out := make([]*adminv1.AdminGig, 0, len(resp.GetGigs()))
	ids := make([]string, 0, len(resp.GetGigs()))
	contentIDs := make([]string, 0, len(resp.GetGigs()))
	for _, gig := range resp.GetGigs() {
		admin := gigForReviewToAdmin(gig)
		out = append(out, admin)
		ids = append(ids, admin.GetClientId())
		if admin.GetContentId() != "" {
			contentIDs = append(contentIDs, admin.GetContentId())
		}
	}
	h.attachGigThumbnails(ctx, out, contentIDs)
	return connect.NewResponse(&adminv1.ListGigsResponse{
		Gigs:       out,
		Pagination: resp.GetPagination(),
		Users:      resolveUserIdentities(ctx, h.userClient, h.media, ids),
	}), nil
}

// attachGigThumbnails best-effort resolves each gig's content hero-media
// thumbnail (rewritten to the same-origin /cdn proxy). A downstream failure
// leaves thumbnails empty rather than failing the list.
func (h *GigHandler) attachGigThumbnails(ctx context.Context, gigs []*adminv1.AdminGig, contentIDs []string) {
	if len(contentIDs) == 0 {
		return
	}
	contents, err := h.contentClient.BatchGetByIds(ctx, contentIDs)
	if err != nil {
		return
	}
	thumbByContent := make(map[string]string, len(contents))
	for _, c := range contents {
		if c == nil {
			continue
		}
		thumbByContent[c.GetContentId()] = c.GetHeroMedia().GetThumbnailUrl()
	}
	for _, g := range gigs {
		if raw := thumbByContent[g.GetContentId()]; raw != "" {
			g.ThumbnailUrl = h.media.RewriteURL(raw)
		}
	}
}

func (h *GigHandler) GetGigDetail(ctx context.Context, req *connect.Request[adminv1.GetGigDetailRequest]) (*connect.Response[adminv1.GetGigDetailResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	gig, err := h.client.GetForReview(ctx, req.Msg.GetGigId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.GetGigDetailResponse{Gig: gigForReviewToAdmin(gig)}), nil
}

func (h *GigHandler) CancelGig(ctx context.Context, req *connect.Request[adminv1.CancelGigRequest]) (*connect.Response[adminv1.CancelGigResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.CancelForStaff(ctx, &gigv1.CancelGigForStaffRequest{
		GigId:   req.Msg.GetGigId(),
		Context: h.service.StaffActorContext(auth.Staff, reasonCode, reason, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	gig := gigForReviewToAdmin(resp.GetGig())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "gig.cancel",
		TargetType: "gig",
		TargetID:   req.Msg.GetGigId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"status": gig.GetStatus(),
		},
		Metadata: map[string]any{
			"content_id": gig.GetContentId(),
			"client_id":  gig.GetClientId(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.CancelGigResponse{Gig: gig}), nil
}

func gigForReviewToAdmin(item *gigv1.GigForReview) *adminv1.AdminGig {
	if item == nil {
		return nil
	}
	return &adminv1.AdminGig{
		GigId:          item.GetGigId(),
		ContentId:      item.GetContentId(),
		ClientId:       item.GetClientId(),
		Title:          item.GetTitle(),
		Status:         item.GetStatus().String(),
		Currency:       item.GetCurrency(),
		EstimatedPrice: item.GetEstimatedPrice(),
		AcceptedPrice:  item.GetAcceptedPrice(),
		CreatedAt:      item.GetCreatedAt(),
		UpdatedAt:      item.GetUpdatedAt(),
	}
}

func adminGigStatusToGigOptional(value string) *gigv1.GigStatus {
	switch value {
	case "open", "GIG_STATUS_OPEN":
		v := gigv1.GigStatus_GIG_STATUS_OPEN
		return &v
	case "hired", "GIG_STATUS_HIRED":
		v := gigv1.GigStatus_GIG_STATUS_HIRED
		return &v
	case "completed", "GIG_STATUS_COMPLETED":
		v := gigv1.GigStatus_GIG_STATUS_COMPLETED
		return &v
	case "cancelled", "GIG_STATUS_CANCELLED":
		v := gigv1.GigStatus_GIG_STATUS_CANCELLED
		return &v
	case "expired", "GIG_STATUS_EXPIRED":
		v := gigv1.GigStatus_GIG_STATUS_EXPIRED
		return &v
	default:
		return nil
	}
}
