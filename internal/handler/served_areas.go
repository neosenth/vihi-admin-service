package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
)

// ---- Served-area (serviceable city) CMS (admin.v1.AdminCatalogService) -----
//
// Served areas are owned by user-service (the serviceability source of truth);
// the city images reuse the booking-service catalog-media R2 pipeline (purpose
// "city"). admin-service is a thin proxy: image URLs round-trip through the
// same-origin /cdn proxy for console preview (rewrite on read, unrewrite on
// write), mirroring the home-banner handlers.

func (h *CatalogHandler) servedAreaToAdmin(a *userv1.ServedArea) *adminv1.AdminServedArea {
	if a == nil {
		return nil
	}
	return &adminv1.AdminServedArea{
		Id:          a.GetId(),
		City:        a.GetCity(),
		DisplayName: a.GetDisplayName(),
		ImageUrl:    h.media.RewriteURL(a.GetImageUrl()),
		Tagline:     a.GetTagline(),
		CenterLat:   a.GetCenterLat(),
		CenterLng:   a.GetCenterLng(),
		RadiusKm:    a.GetRadiusKm(),
		SortOrder:   a.GetSortOrder(),
		Active:      a.GetActive(),
	}
}

func (h *CatalogHandler) adminServedAreaToUser(a *adminv1.AdminServedArea) *userv1.ServedArea {
	if a == nil {
		return nil
	}
	return &userv1.ServedArea{
		Id:          a.GetId(),
		City:        a.GetCity(),
		DisplayName: a.GetDisplayName(),
		ImageUrl:    h.media.UnrewriteURL(a.GetImageUrl()),
		Tagline:     a.GetTagline(),
		CenterLat:   a.GetCenterLat(),
		CenterLng:   a.GetCenterLng(),
		RadiusKm:    a.GetRadiusKm(),
		SortOrder:   a.GetSortOrder(),
		Active:      a.GetActive(),
	}
}

func (h *CatalogHandler) ListServedAreas(ctx context.Context, req *connect.Request[adminv1.ListServedAreasRequest]) (*connect.Response[adminv1.ListServedAreasResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.userClient.StaffListServedAreas(ctx, &userv1.StaffListServedAreasRequest{})
	if err != nil {
		return nil, toConnectError(err)
	}
	areas := make([]*adminv1.AdminServedArea, 0, len(resp.GetAreas()))
	for _, a := range resp.GetAreas() {
		areas = append(areas, h.servedAreaToAdmin(a))
	}
	return connect.NewResponse(&adminv1.ListServedAreasResponse{Areas: areas}), nil
}

func (h *CatalogHandler) UpsertServedArea(ctx context.Context, req *connect.Request[adminv1.UpsertServedAreaRequest]) (*connect.Response[adminv1.UpsertServedAreaResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetArea() == nil {
		return nil, connectErrorInvalid("area is required")
	}
	if req.Msg.GetArea().GetCity() == "" {
		return nil, connectErrorInvalid("city is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.StaffUpsertServedArea(ctx, &userv1.StaffUpsertServedAreaRequest{
		Area: h.adminServedAreaToUser(req.Msg.GetArea()),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.servedAreaToAdmin(resp.GetArea())
	action := "served_area.update"
	if req.Msg.GetArea().GetId() == "" {
		action = "served_area.create"
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "served_area",
		TargetID:   saved.GetId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"city":       saved.GetCity(),
			"active":     saved.GetActive(),
			"sort_order": saved.GetSortOrder(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpsertServedAreaResponse{Area: saved}), nil
}

func (h *CatalogHandler) DeactivateServedArea(ctx context.Context, req *connect.Request[adminv1.DeactivateServedAreaRequest]) (*connect.Response[adminv1.DeactivateServedAreaResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetId() == "" {
		return nil, connectErrorInvalid("id is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.StaffDeactivateServedArea(ctx, &userv1.StaffDeactivateServedAreaRequest{
		Id: req.Msg.GetId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.servedAreaToAdmin(resp.GetArea())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "served_area.deactivate",
		TargetType: "served_area",
		TargetID:   req.Msg.GetId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After:      map[string]any{"active": saved.GetActive()},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.DeactivateServedAreaResponse{Area: saved}), nil
}
