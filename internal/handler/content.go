package handler

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	contentv1 "git.xsenth.com/neosenth/vihi-gen-go/content/v1"
)

type ContentHandler struct {
	service    *service.Service
	client     *client.ContentClient
	userClient *client.UserClient
	media      *MediaProxy
}

func NewContentHandler(svc *service.Service, contentClient *client.ContentClient, userClient *client.UserClient, media *MediaProxy) *ContentHandler {
	return &ContentHandler{service: svc, client: contentClient, userClient: userClient, media: media}
}

var _ adminv1connect.AdminContentServiceHandler = (*ContentHandler)(nil)

func (h *ContentHandler) ListContent(ctx context.Context, req *connect.Request[adminv1.ListContentRequest]) (*connect.Response[adminv1.ListContentResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.client.ListForReview(ctx, &contentv1.ListContentForReviewRequest{
		CreatorId:       req.Msg.GetCreatorId(),
		Query:           req.Msg.GetQuery(),
		ContentType:     adminContentTypeToContent(req.Msg.GetContentType()),
		ModerationState: adminModerationToContentOptional(req.Msg.GetModerationState()),
		Pagination:      req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	out := make([]*adminv1.AdminContent, 0, len(resp.GetItems()))
	ids := make([]string, 0, len(resp.GetItems()))
	for _, item := range resp.GetItems() {
		admin := contentForReviewToAdmin(item)
		admin.ThumbnailUrl = h.media.RewriteURL(admin.GetThumbnailUrl())
		admin.HlsUrl = h.media.RewriteURL(admin.GetHlsUrl())
		out = append(out, admin)
		ids = append(ids, admin.GetCreatorId())
	}
	return connect.NewResponse(&adminv1.ListContentResponse{
		Content:    out,
		Pagination: resp.GetPagination(),
		Users:      resolveUserIdentities(ctx, h.userClient, h.media, ids),
	}), nil
}

func (h *ContentHandler) GetContentDetail(ctx context.Context, req *connect.Request[adminv1.GetContentDetailRequest]) (*connect.Response[adminv1.GetContentDetailResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	content, err := h.client.GetForReview(ctx, req.Msg.GetContentId())
	if err != nil {
		return nil, toConnectError(err)
	}
	admin := contentForReviewToAdmin(content)
	admin.ThumbnailUrl = h.media.RewriteURL(admin.GetThumbnailUrl())
	admin.HlsUrl = h.media.RewriteURL(admin.GetHlsUrl())
	return connect.NewResponse(&adminv1.GetContentDetailResponse{Content: admin}), nil
}

func (h *ContentHandler) HideContent(ctx context.Context, req *connect.Request[adminv1.HideContentRequest]) (*connect.Response[adminv1.HideContentResponse], error) {
	content, err := h.setModeration(ctx, req.Header(), req.Msg.GetContentId(), adminv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN, req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.HideContentResponse{Content: content}), nil
}

func (h *ContentHandler) RestoreContent(ctx context.Context, req *connect.Request[adminv1.RestoreContentRequest]) (*connect.Response[adminv1.RestoreContentResponse], error) {
	content, err := h.setModeration(ctx, req.Header(), req.Msg.GetContentId(), adminv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED, req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.RestoreContentResponse{Content: content}), nil
}

func (h *ContentHandler) TombstoneContent(ctx context.Context, req *connect.Request[adminv1.TombstoneContentRequest]) (*connect.Response[adminv1.TombstoneContentResponse], error) {
	content, err := h.setModeration(ctx, req.Header(), req.Msg.GetContentId(), adminv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED, req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.TombstoneContentResponse{Content: content}), nil
}

func (h *ContentHandler) setModeration(ctx context.Context, header http.Header, contentID string, state adminv1.ContentModerationState, reason *adminv1.AdminMutationReason) (*adminv1.AdminContent, error) {
	auth, err := h.service.AuthenticateRequest(ctx, header)
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reasonText, requestID := mutationParts(reason)
	resp, err := h.client.SetModerationState(ctx, &contentv1.SetContentModerationStateRequest{
		ContentId:       contentID,
		ModerationState: adminModerationToContent(state),
		Context:         h.service.StaffActorContext(auth.Staff, reasonCode, reasonText, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	content := contentForReviewToAdmin(resp.GetContent())
	if err := h.service.RecordAudit(ctx, auth, header, service.AuditRecord{
		RequestID:  requestID,
		Action:     contentAuditAction(state),
		TargetType: "content",
		TargetID:   contentID,
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"moderation_state": content.GetModerationState().String(),
			"visibility":       content.GetVisibility(),
			"state":            content.GetState(),
		},
		Metadata: map[string]any{
			"creator_id": content.GetCreatorId(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return content, nil
}

func contentAuditAction(state adminv1.ContentModerationState) string {
	switch state {
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN:
		return "content.hide"
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED:
		return "content.restore"
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED:
		return "content.tombstone"
	default:
		return "content.moderate"
	}
}

func contentForReviewToAdmin(item *contentv1.ContentForReview) *adminv1.AdminContent {
	if item == nil {
		return nil
	}
	return &adminv1.AdminContent{
		ContentId:       item.GetContentId(),
		CreatorId:       item.GetCreatorId(),
		ContentType:     item.GetContentType().String(),
		State:           item.GetState().String(),
		Visibility:      item.GetVisibility().String(),
		ModerationState: contentModerationToAdmin(item.GetModerationState()),
		ThumbnailUrl:    item.GetHeroMedia().GetThumbnailUrl(),
		HlsUrl:          item.GetHeroMedia().GetHlsUrl(),
		BodyText:        item.GetBodyText(),
		CreatedAt:       item.GetCreatedAt(),
		UpdatedAt:       item.GetUpdatedAt(),
	}
}

func adminContentTypeToContent(value string) *contentv1.ContentType {
	switch value {
	case "gig_post", "CONTENT_TYPE_GIG_POST":
		v := contentv1.ContentType_CONTENT_TYPE_GIG_POST
		return &v
	case "video_post", "CONTENT_TYPE_VIDEO_POST":
		v := contentv1.ContentType_CONTENT_TYPE_VIDEO_POST
		return &v
	default:
		return nil
	}
}

func adminModerationToContentOptional(value adminv1.ContentModerationState) *contentv1.ContentModerationState {
	if value == adminv1.ContentModerationState_CONTENT_MODERATION_STATE_UNSPECIFIED {
		return nil
	}
	v := adminModerationToContent(value)
	return &v
}

func adminModerationToContent(value adminv1.ContentModerationState) contentv1.ContentModerationState {
	switch value {
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_NONE:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_NONE
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_UNDER_REVIEW:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_UNDER_REVIEW
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED
	case adminv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED
	default:
		return contentv1.ContentModerationState_CONTENT_MODERATION_STATE_UNSPECIFIED
	}
}

func contentModerationToAdmin(value contentv1.ContentModerationState) adminv1.ContentModerationState {
	switch value {
	case contentv1.ContentModerationState_CONTENT_MODERATION_STATE_NONE:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_NONE
	case contentv1.ContentModerationState_CONTENT_MODERATION_STATE_UNDER_REVIEW:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_UNDER_REVIEW
	case contentv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_HIDDEN
	case contentv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_POLICY_TOMBSTONED
	case contentv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_RESTORED
	default:
		return adminv1.ContentModerationState_CONTENT_MODERATION_STATE_UNSPECIFIED
	}
}
