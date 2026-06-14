package handler

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
)

type StaffHandler struct {
	service *service.Service
	repo    *repository.Repository
}

func NewStaffHandler(svc *service.Service, repo *repository.Repository) *StaffHandler {
	return &StaffHandler{service: svc, repo: repo}
}

var _ adminv1connect.AdminStaffServiceHandler = (*StaffHandler)(nil)

func (h *StaffHandler) ListStaff(ctx context.Context, req *connect.Request[adminv1.ListStaffRequest]) (*connect.Response[adminv1.ListStaffResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	page, pageSize := pagination(req.Msg.GetPagination(), 50, 100)
	role := service.AdminRoleToKey(req.Msg.GetRole())
	if role == models.RoleOwner && auth.Staff.RoleKey != models.RoleOwner {
		return nil, toConnectError(service.ErrPermissionDenied)
	}
	staff, total, err := h.repo.ListStaff(ctx, repository.StaffListFilter{
		Query:  req.Msg.GetQuery(),
		Role:   role,
		Status: service.ProtoStatusToKey(req.Msg.GetStatus()),
		Limit:  int(pageSize),
		Offset: int((page - 1) * pageSize),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	out := make([]*adminv1.AdminStaffMember, len(staff))
	for i, item := range staff {
		out[i] = staffToProto(item)
	}
	return connect.NewResponse(&adminv1.ListStaffResponse{Staff: out, Pagination: paginationResponse(page, pageSize, total)}), nil
}

func (h *StaffHandler) GrantStaffAccess(ctx context.Context, req *connect.Request[adminv1.GrantStaffAccessRequest]) (*connect.Response[adminv1.GrantStaffAccessResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("GrantStaffAccess is deprecated; use CreateStaffAccount"))
}

func (h *StaffHandler) CreateStaffAccount(ctx context.Context, req *connect.Request[adminv1.CreateStaffAccountRequest]) (*connect.Response[adminv1.CreateStaffAccountResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, tempPassword, err := h.service.CreateStaffAccount(ctx, auth.Staff, req.Msg.GetEmail(), req.Msg.GetDisplayName(), service.AdminRoleToKey(req.Msg.GetRole()), reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.CreateStaffAccountResponse{Staff: staffToProto(staff), TemporaryPassword: tempPassword}), nil
}

func (h *StaffHandler) UpdateStaffRole(ctx context.Context, req *connect.Request[adminv1.UpdateStaffRoleRequest]) (*connect.Response[adminv1.UpdateStaffRoleResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, err := h.service.UpdateStaffRole(ctx, auth.Staff, id, service.AdminRoleToKey(req.Msg.GetRole()), reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpdateStaffRoleResponse{Staff: staffToProto(staff)}), nil
}

func (h *StaffHandler) SuspendStaff(ctx context.Context, req *connect.Request[adminv1.SuspendStaffRequest]) (*connect.Response[adminv1.SuspendStaffResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, err := h.service.ChangeStaffStatus(ctx, auth.Staff, id, models.StatusSuspended, reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.SuspendStaffResponse{Staff: staffToProto(staff)}), nil
}

func (h *StaffHandler) ReinstateStaff(ctx context.Context, req *connect.Request[adminv1.ReinstateStaffRequest]) (*connect.Response[adminv1.ReinstateStaffResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, err := h.service.ChangeStaffStatus(ctx, auth.Staff, id, models.StatusActive, reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ReinstateStaffResponse{Staff: staffToProto(staff)}), nil
}

func (h *StaffHandler) RevokeStaffAccess(ctx context.Context, req *connect.Request[adminv1.RevokeStaffAccessRequest]) (*connect.Response[adminv1.RevokeStaffAccessResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, err := h.service.ChangeStaffStatus(ctx, auth.Staff, id, models.StatusRevoked, reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RevokeStaffAccessResponse{Staff: staffToProto(staff)}), nil
}

func (h *StaffHandler) ResetStaffPassword(ctx context.Context, req *connect.Request[adminv1.ResetStaffPasswordRequest]) (*connect.Response[adminv1.ResetStaffPasswordResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, tempPassword, err := h.service.ResetStaffPassword(ctx, auth.Staff, id, reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ResetStaffPasswordResponse{Staff: staffToProto(staff), TemporaryPassword: tempPassword}), nil
}

func (h *StaffHandler) ResetStaffTotp(ctx context.Context, req *connect.Request[adminv1.ResetStaffTotpRequest]) (*connect.Response[adminv1.ResetStaffTotpResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	id, err := parseUUID(req.Msg.GetStaffMemberId(), "staff_member_id")
	if err != nil {
		return nil, err
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	staff, err := h.service.ResetStaffTOTP(ctx, auth.Staff, id, reasonCode, reason, requestID)
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ResetStaffTotpResponse{Staff: staffToProto(staff)}), nil
}

func pagination(p *commonv1.PaginationRequest, defaultPageSize, maxPageSize int32) (int32, int32) {
	page := int32(1)
	pageSize := defaultPageSize
	if p != nil {
		if p.Page > 0 {
			page = p.Page
		}
		if p.PageSize > 0 {
			pageSize = p.PageSize
		}
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	return page, pageSize
}

func paginationResponse(page, pageSize int32, total int64) *commonv1.PaginationResponse {
	totalPages := int32(0)
	if pageSize > 0 {
		totalPages = int32((total + int64(pageSize) - 1) / int64(pageSize))
	}
	return &commonv1.PaginationResponse{
		Page:        page,
		PageSize:    pageSize,
		TotalItems:  total,
		TotalPages:  totalPages,
		HasNext:     page < totalPages,
		HasPrevious: page > 1,
	}
}
