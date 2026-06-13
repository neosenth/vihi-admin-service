package handler

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
)

// AppHandler serves staff management of the app update policy. The data lives in
// the user-service DB; this handler forwards to InternalUserService.
type AppHandler struct {
	service    *service.Service
	userClient *client.UserClient
}

func NewAppHandler(svc *service.Service, userClient *client.UserClient) *AppHandler {
	return &AppHandler{service: svc, userClient: userClient}
}

var _ adminv1connect.AdminAppUpdateServiceHandler = (*AppHandler)(nil)

func (h *AppHandler) ListAppUpdatePolicies(ctx context.Context, req *connect.Request[adminv1.ListAppUpdatePoliciesRequest]) (*connect.Response[adminv1.ListAppUpdatePoliciesResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.userClient.GetAppUpdatePolicies(ctx)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ListAppUpdatePoliciesResponse{Policies: resp.GetPolicies()}), nil
}

func (h *AppHandler) UpdateAppUpdatePolicy(ctx context.Context, req *connect.Request[adminv1.UpdateAppUpdatePolicyRequest]) (*connect.Response[adminv1.UpdateAppUpdatePolicyResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, toConnectError(err)
	}
	in := req.Msg.GetPolicy()
	if in == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("policy is required"))
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.UpsertAppUpdatePolicy(ctx, &userv1.UpsertAppUpdatePolicyRequest{
		Policy:  in,
		Context: h.service.StaffActorContext(auth.Staff, reasonCode, reason, requestID),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "app.update_policy",
		TargetType: "app_update_policy",
		TargetID:   in.GetPlatform(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"platform":     in.GetPlatform(),
			"min_build":    in.GetMinBuild(),
			"latest_build": in.GetLatestBuild(),
			"force_update": in.GetForceUpdate(),
			"store_url":    in.GetStoreUrl(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpdateAppUpdatePolicyResponse{Policy: resp.GetPolicy()}), nil
}
