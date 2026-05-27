package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
)

type SessionHandler struct {
	service *service.Service
}

func NewSessionHandler(svc *service.Service) *SessionHandler {
	return &SessionHandler{service: svc}
}

var _ adminv1connect.AdminSessionServiceHandler = (*SessionHandler)(nil)

func (h *SessionHandler) StartPasswordLogin(ctx context.Context, req *connect.Request[adminv1.StartPasswordLoginRequest]) (*connect.Response[adminv1.StartPasswordLoginResponse], error) {
	_, challengeToken, staff, enrolled, err := h.service.StartPasswordLogin(ctx, req.Msg.GetEmail(), req.Msg.GetPassword())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.StartPasswordLoginResponse{
		LoginChallengeId: challengeToken,
		TotpEnrolled:     enrolled,
		Staff:            staffToProto(staff),
	}), nil
}

func (h *SessionHandler) CompleteTotpLogin(ctx context.Context, req *connect.Request[adminv1.CompleteTotpLoginRequest]) (*connect.Response[adminv1.CompleteTotpLoginResponse], error) {
	session, token, staff, err := h.service.CompleteTOTPLogin(ctx, req.Msg.GetLoginChallengeId(), req.Msg.GetTotpCode(), clientIP(req.Header()), req.Header().Get("User-Agent"), false)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.CompleteTotpLoginResponse{
		Session:      sessionToProto(session),
		SessionToken: token,
		Staff:        staffToProto(staff),
	}), nil
}

func (h *SessionHandler) EnrollTotp(ctx context.Context, req *connect.Request[adminv1.EnrollTotpRequest]) (*connect.Response[adminv1.EnrollTotpResponse], error) {
	cred, uri, secret, err := h.service.EnrollTOTP(ctx, req.Msg.GetLoginChallengeId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.EnrollTotpResponse{
		TotpIssuer:    cred.Issuer,
		TotpLabel:     cred.Label,
		TotpUri:       uri,
		SecretDisplay: secret,
	}), nil
}

func (h *SessionHandler) VerifyTotpEnrollment(ctx context.Context, req *connect.Request[adminv1.VerifyTotpEnrollmentRequest]) (*connect.Response[adminv1.VerifyTotpEnrollmentResponse], error) {
	session, token, staff, err := h.service.CompleteTOTPLogin(ctx, req.Msg.GetLoginChallengeId(), req.Msg.GetTotpCode(), clientIP(req.Header()), req.Header().Get("User-Agent"), true)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.VerifyTotpEnrollmentResponse{
		Session:      sessionToProto(session),
		SessionToken: token,
		Staff:        staffToProto(staff),
	}), nil
}

func (h *SessionHandler) GetAdminMe(ctx context.Context, req *connect.Request[adminv1.GetAdminMeRequest]) (*connect.Response[adminv1.GetAdminMeResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.GetAdminMeResponse{
		Staff:   staffToProto(auth.Staff),
		Session: sessionToProto(auth.Session),
	}), nil
}

func (h *SessionHandler) ChangeOwnPassword(ctx context.Context, req *connect.Request[adminv1.ChangeOwnPasswordRequest]) (*connect.Response[adminv1.ChangeOwnPasswordResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	staff, err := h.service.ChangeOwnPassword(ctx, auth, req.Msg.GetCurrentPassword(), req.Msg.GetNewPassword())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		Action:     "session.change_password",
		TargetType: "staff_member",
		TargetID:   staff.ID.String(),
		After: map[string]any{
			"password_reset_required": staff.PasswordResetRequired,
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ChangeOwnPasswordResponse{Success: true, Staff: staffToProto(staff)}), nil
}

func (h *SessionHandler) Logout(ctx context.Context, req *connect.Request[adminv1.LogoutRequest]) (*connect.Response[adminv1.LogoutResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.Logout(ctx, auth.Session); err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		Action:     "session.logout",
		TargetType: "admin_session",
		TargetID:   auth.Session.ID.String(),
		After: map[string]any{
			"revoked": true,
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.LogoutResponse{Success: true}), nil
}
