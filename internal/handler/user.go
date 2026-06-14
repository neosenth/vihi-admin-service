package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
)

type UserHandler struct {
	service            *service.Service
	userClient         *client.UserClient
	contentClient      *client.ContentClient
	gigClient          *client.GigClient
	verificationClient *client.VerificationClient
	media              *MediaProxy
}

func NewUserHandler(
	svc *service.Service,
	userClient *client.UserClient,
	contentClient *client.ContentClient,
	gigClient *client.GigClient,
	verificationClient *client.VerificationClient,
	media *MediaProxy,
) *UserHandler {
	return &UserHandler{
		service:            svc,
		userClient:         userClient,
		contentClient:      contentClient,
		gigClient:          gigClient,
		verificationClient: verificationClient,
		media:              media,
	}
}

var _ adminv1connect.AdminUserServiceHandler = (*UserHandler)(nil)

func (h *UserHandler) ListUsers(ctx context.Context, req *connect.Request[adminv1.ListUsersRequest]) (*connect.Response[adminv1.ListUsersResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.userClient.ListUsersForStaff(ctx, &userv1.ListUsersForStaffRequest{
		Query:           req.Msg.GetQuery(),
		Role:            roleFilter(req.Msg.GetRole()),
		Banned:          req.Msg.Banned,
		DeletionPending: req.Msg.DeletionPending,
		Pagination:      req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	users := resp.GetUsers()
	for _, u := range users {
		u.AvatarUrl = h.media.RewriteURL(u.GetAvatarUrl())
	}
	return connect.NewResponse(&adminv1.ListUsersResponse{
		Users:      users,
		Pagination: resp.GetPagination(),
	}), nil
}

func (h *UserHandler) GetUserDetail(ctx context.Context, req *connect.Request[adminv1.GetUserDetailRequest]) (*connect.Response[adminv1.GetUserDetailResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	user, err := h.userClient.GetUser(ctx, req.Msg.GetUserId())
	if err != nil {
		return nil, toConnectError(err)
	}
	user.AvatarUrl = h.media.RewriteURL(user.GetAvatarUrl())
	detail := &adminv1.AdminUserDetail{User: user}
	// Best-effort enrichment: a downstream failure must not block the core detail.
	if summary, sErr := h.verificationClient.GetSummary(ctx, req.Msg.GetUserId()); sErr == nil {
		detail.VerificationSummary = summary
	}
	if count, cErr := h.contentClient.CountByCreator(ctx, req.Msg.GetUserId()); cErr == nil {
		detail.ContentCount = count
	}
	if count, gErr := h.gigClient.CountByUser(ctx, req.Msg.GetUserId()); gErr == nil {
		detail.GigCount = count
	}
	return connect.NewResponse(&adminv1.GetUserDetailResponse{Detail: detail}), nil
}

func (h *UserHandler) BanUser(ctx context.Context, req *connect.Request[adminv1.BanUserRequest]) (*connect.Response[adminv1.BanUserResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetMutationReason())
	resp, err := h.userClient.SetUserBanState(ctx, &userv1.SetUserBanStateRequest{
		UserId:   req.Msg.GetUserId(),
		Banned:   true,
		Reason:   req.Msg.GetReason(),
		BanUntil: req.Msg.GetBanUntil(),
		Context:  h.service.StaffActorContext(auth.Staff, reasonCode, reason, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "user.ban",
		TargetType: "user",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"is_banned":    resp.GetUser().GetIsBanned(),
			"banned_until": resp.GetUser().GetBannedUntil(),
		},
		Metadata: map[string]any{
			"ban_reason_present": req.Msg.GetReason() != "",
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.BanUserResponse{User: resp.GetUser()}), nil
}

func (h *UserHandler) UnbanUser(ctx context.Context, req *connect.Request[adminv1.UnbanUserRequest]) (*connect.Response[adminv1.UnbanUserResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetMutationReason())
	resp, err := h.userClient.SetUserBanState(ctx, &userv1.SetUserBanStateRequest{
		UserId:  req.Msg.GetUserId(),
		Banned:  false,
		Context: h.service.StaffActorContext(auth.Staff, reasonCode, reason, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "user.unban",
		TargetType: "user",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"is_banned": resp.GetUser().GetIsBanned(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UnbanUserResponse{User: resp.GetUser()}), nil
}

func (h *UserHandler) RevokeUserSessions(ctx context.Context, req *connect.Request[adminv1.RevokeUserSessionsRequest]) (*connect.Response[adminv1.RevokeUserSessionsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetMutationReason())
	resp, err := h.userClient.RevokeUserSessionsForStaff(ctx, &userv1.RevokeUserSessionsForStaffRequest{
		UserId:  req.Msg.GetUserId(),
		Context: h.service.StaffActorContext(auth.Staff, reasonCode, reason, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "user.revoke_sessions",
		TargetType: "user",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"revoked_count": resp.GetRevokedCount(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RevokeUserSessionsResponse{RevokedCount: resp.GetRevokedCount()}), nil
}

func (h *UserHandler) RevealUserContact(ctx context.Context, req *connect.Request[adminv1.RevealUserContactRequest]) (*connect.Response[adminv1.RevealUserContactResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	user, err := h.userClient.GetUser(ctx, req.Msg.GetUserId())
	if err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetMutationReason())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "user.reveal_contact",
		TargetType: "user",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		Metadata: map[string]any{
			"email_revealed": user.GetEmail() != "",
			"phone_revealed": user.GetPhone() != "",
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RevealUserContactResponse{
		Email: user.GetEmail(),
		Phone: user.GetPhone(),
	}), nil
}
