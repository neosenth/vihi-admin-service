package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	verificationv1 "git.xsenth.com/neosenth/vihi-gen-go/verification/v1"
)

type VerificationHandler struct {
	service    *service.Service
	client     *client.VerificationClient
	userClient *client.UserClient
	media      *MediaProxy
}

func NewVerificationHandler(svc *service.Service, verificationClient *client.VerificationClient, userClient *client.UserClient, media *MediaProxy) *VerificationHandler {
	return &VerificationHandler{service: svc, client: verificationClient, userClient: userClient, media: media}
}

var _ adminv1connect.AdminVerificationServiceHandler = (*VerificationHandler)(nil)

func (h *VerificationHandler) ListVerificationAttempts(ctx context.Context, req *connect.Request[adminv1.ListVerificationAttemptsRequest]) (*connect.Response[adminv1.ListVerificationAttemptsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleVerificationReviewer, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.client.ListAttempts(ctx, &verificationv1.ListVerificationAttemptsForReviewRequest{
		UserId:           req.Msg.GetUserId(),
		VerificationType: req.Msg.GetVerificationType(),
		Status:           req.Msg.GetStatus(),
		Pagination:       req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	ids := make([]string, 0, len(resp.GetAttempts()))
	for _, a := range resp.GetAttempts() {
		ids = append(ids, a.GetUserId())
	}
	return connect.NewResponse(&adminv1.ListVerificationAttemptsResponse{
		Attempts:   resp.GetAttempts(),
		Pagination: resp.GetPagination(),
		Users:      resolveUserIdentities(ctx, h.userClient, h.media, ids),
	}), nil
}

func (h *VerificationHandler) GetVerificationAttempt(ctx context.Context, req *connect.Request[adminv1.GetVerificationAttemptRequest]) (*connect.Response[adminv1.GetVerificationAttemptResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	// This returns raw biometric evidence (selfie image/video, Aadhaar portrait,
	// Digio payloads), so it is restricted to admin-tier roles and the verification
	// reviewer — Support can see attempt lists/status but not the underlying media.
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	inspection, err := h.client.GetAttempt(ctx, req.Msg.GetAttemptId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.GetVerificationAttemptResponse{
		Attempt:           inspection.GetAttempt(),
		Artifacts:         inspection.GetArtifacts(),
		IdentityDocuments: inspection.GetIdentityDocuments(),
		ProviderEvents:    inspection.GetProviderEvents(),
	}), nil
}

func (h *VerificationHandler) ApplyManualReviewDecision(ctx context.Context, req *connect.Request[adminv1.ApplyManualReviewDecisionRequest]) (*connect.Response[adminv1.ApplyManualReviewDecisionResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.ApplyManualReviewDecision(ctx, &verificationv1.ApplyManualReviewDecisionRequest{
		AttemptId: req.Msg.GetAttemptId(),
		Approved:  req.Msg.GetApproved(),
		Context: &verificationv1.StaffMutationContext{
			ActorStaffId:      auth.Staff.ID.String(),
			ActorEmail:        auth.Staff.Email,
			ActorDisplayName:  auth.Staff.DisplayName,
			ActorRoleSnapshot: auth.Staff.RoleKey,
			ReasonCode:        reasonCode,
			Reason:            reason,
			RequestId:         requestID,
		},
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "verification.review",
		TargetType: "verification_attempt",
		TargetID:   req.Msg.GetAttemptId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"approved": req.Msg.GetApproved(),
			"status":   resp.GetAttempt().GetStatus().String(),
		},
		Metadata: map[string]any{
			"user_id":           resp.GetAttempt().GetUserId(),
			"verification_type": resp.GetAttempt().GetVerificationType().String(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ApplyManualReviewDecisionResponse{Attempt: resp.GetAttempt(), Summary: resp.GetSummary()}), nil
}

func (h *VerificationHandler) RevokeVerification(ctx context.Context, req *connect.Request[adminv1.RevokeVerificationRequest]) (*connect.Response[adminv1.RevokeVerificationResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.RevokeUserVerification(ctx, &verificationv1.RevokeUserVerificationRequest{
		UserId:           req.Msg.GetUserId(),
		VerificationType: req.Msg.GetVerificationType(),
		GovernmentIdType: req.Msg.GetGovernmentIdType(),
		AttemptId:        req.Msg.GetAttemptId(),
		Context: &verificationv1.StaffMutationContext{
			ActorStaffId:      auth.Staff.ID.String(),
			ActorEmail:        auth.Staff.Email,
			ActorDisplayName:  auth.Staff.DisplayName,
			ActorRoleSnapshot: auth.Staff.RoleKey,
			ReasonCode:        reasonCode,
			Reason:            reason,
			RequestId:         requestID,
		},
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "verification.revoke",
		TargetType: "user_verification",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"verification_type": req.Msg.GetVerificationType().String(),
			"revoked":           true,
		},
		Metadata: map[string]any{
			"attempt_id":         req.Msg.GetAttemptId(),
			"government_id_type": req.Msg.GetGovernmentIdType().String(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RevokeVerificationResponse{Summary: resp.GetSummary()}), nil
}

func (h *VerificationHandler) RevokeAllVerifications(ctx context.Context, req *connect.Request[adminv1.RevokeAllVerificationsRequest]) (*connect.Response[adminv1.RevokeAllVerificationsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleVerificationReviewer); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.RevokeAllUserVerifications(ctx, &verificationv1.RevokeAllUserVerificationsRequest{
		UserId: req.Msg.GetUserId(),
		Context: &verificationv1.StaffMutationContext{
			ActorStaffId:      auth.Staff.ID.String(),
			ActorEmail:        auth.Staff.Email,
			ActorDisplayName:  auth.Staff.DisplayName,
			ActorRoleSnapshot: auth.Staff.RoleKey,
			ReasonCode:        reasonCode,
			Reason:            reason,
			RequestId:         requestID,
		},
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "verification.revoke_all",
		TargetType: "user_verification",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"selfie_status":        resp.GetSummary().GetSelfieStatus().String(),
			"government_id_status": resp.GetSummary().GetGovernmentIdStatus().String(),
			"badge_state":          resp.GetSummary().GetBadgeState().String(),
			"revoked":              true,
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RevokeAllVerificationsResponse{Summary: resp.GetSummary()}), nil
}
