package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
)

// ---- Home-banner CMS (admin.v1.AdminCatalogService) -----------------------

// bookingBannerToAdmin maps a booking StaffHomeBanner to the admin shape,
// rewriting the image URL through the same-origin /cdn proxy for console preview.
func (h *CatalogHandler) bookingBannerToAdmin(sb *bookingv1.StaffHomeBanner) *adminv1.AdminHomeBanner {
	if sb == nil || sb.GetBanner() == nil {
		return nil
	}
	b := sb.GetBanner()
	return &adminv1.AdminHomeBanner{
		BannerId:    b.GetId(),
		Placement:   b.GetPlacement(),
		Title:       b.GetTitle(),
		Subtitle:    b.GetSubtitle(),
		Badge:       b.GetBadge(),
		ImageUrl:    h.media.RewriteURL(b.GetImageUrl()),
		CtaLabel:    b.GetCtaLabel(),
		CtaDeeplink: b.GetCtaDeeplink(),
		PriceHint:   b.GetPriceHint(),
		SortOrder:   b.GetSortOrder(),
		Active:      sb.GetActive(),
		StartsAt:    sb.GetStartsAt(),
		EndsAt:      sb.GetEndsAt(),
	}
}

// adminBannerToBooking maps an inbound admin banner onto the booking staff shape,
// persisting the canonical CDN image URL (UnrewriteURL undoes any /cdn proxy
// path the console may echo on save).
func (h *CatalogHandler) adminBannerToBooking(b *adminv1.AdminHomeBanner) *bookingv1.StaffHomeBanner {
	if b == nil {
		return nil
	}
	return &bookingv1.StaffHomeBanner{
		Banner: &bookingv1.HomeBanner{
			Id:          b.GetBannerId(),
			Placement:   b.GetPlacement(),
			Title:       b.GetTitle(),
			Subtitle:    b.GetSubtitle(),
			Badge:       b.GetBadge(),
			ImageUrl:    h.media.UnrewriteURL(b.GetImageUrl()),
			CtaLabel:    b.GetCtaLabel(),
			CtaDeeplink: b.GetCtaDeeplink(),
			PriceHint:   b.GetPriceHint(),
			SortOrder:   b.GetSortOrder(),
		},
		Active:   b.GetActive(),
		StartsAt: b.GetStartsAt(),
		EndsAt:   b.GetEndsAt(),
	}
}

func (h *CatalogHandler) ListHomeBanners(ctx context.Context, req *connect.Request[adminv1.ListHomeBannersRequest]) (*connect.Response[adminv1.ListHomeBannersResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.bookingClient.StaffListHomeBanners(ctx, &bookingv1.StaffListHomeBannersRequest{})
	if err != nil {
		return nil, toConnectError(err)
	}
	banners := make([]*adminv1.AdminHomeBanner, 0, len(resp.GetBanners()))
	for _, b := range resp.GetBanners() {
		if admin := h.bookingBannerToAdmin(b); admin != nil {
			banners = append(banners, admin)
		}
	}
	return connect.NewResponse(&adminv1.ListHomeBannersResponse{Banners: banners}), nil
}

func (h *CatalogHandler) UpsertHomeBanner(ctx context.Context, req *connect.Request[adminv1.UpsertHomeBannerRequest]) (*connect.Response[adminv1.UpsertHomeBannerResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetBanner() == nil {
		return nil, connectErrorInvalid("banner is required")
	}
	if req.Msg.GetBanner().GetPlacement() == "" {
		return nil, connectErrorInvalid("placement is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.StaffUpsertHomeBanner(ctx, &bookingv1.StaffUpsertHomeBannerRequest{
		Banner: h.adminBannerToBooking(req.Msg.GetBanner()),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.bookingBannerToAdmin(resp.GetBanner())
	action := "home_banner.update"
	if req.Msg.GetBanner().GetBannerId() == "" {
		action = "home_banner.create"
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "home_banner",
		TargetID:   saved.GetBannerId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"placement":  saved.GetPlacement(),
			"title":      saved.GetTitle(),
			"active":     saved.GetActive(),
			"sort_order": saved.GetSortOrder(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpsertHomeBannerResponse{Banner: saved}), nil
}

func (h *CatalogHandler) DeactivateHomeBanner(ctx context.Context, req *connect.Request[adminv1.DeactivateHomeBannerRequest]) (*connect.Response[adminv1.DeactivateHomeBannerResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetBannerId() == "" {
		return nil, connectErrorInvalid("banner_id is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.StaffDeactivateHomeBanner(ctx, &bookingv1.StaffDeactivateHomeBannerRequest{
		BannerId: req.Msg.GetBannerId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.bookingBannerToAdmin(resp.GetBanner())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "home_banner.deactivate",
		TargetType: "home_banner",
		TargetID:   req.Msg.GetBannerId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After:      map[string]any{"active": saved.GetActive()},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.DeactivateHomeBannerResponse{Banner: saved}), nil
}

// ---- Curated catalog/banner image upload (presigned PUT proxy) -------------

func (h *CatalogHandler) InitiateCatalogMediaUpload(ctx context.Context, req *connect.Request[adminv1.InitiateCatalogMediaUploadRequest]) (*connect.Response[adminv1.InitiateCatalogMediaUploadResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.bookingClient.StaffInitiateCatalogMediaUpload(ctx, &bookingv1.StaffInitiateCatalogMediaUploadRequest{
		Filename:    req.Msg.GetFilename(),
		ContentType: req.Msg.GetContentType(),
		FileSize:    req.Msg.GetFileSize(),
		Purpose:     req.Msg.GetPurpose(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.InitiateCatalogMediaUploadResponse{
		UploadUrl: resp.GetUploadUrl(),
		Headers:   resp.GetHeaders(),
		UploadId:  resp.GetUploadId(),
		ExpiresAt: resp.GetExpiresAt(),
	}), nil
}

func (h *CatalogHandler) ConfirmCatalogMediaUpload(ctx context.Context, req *connect.Request[adminv1.ConfirmCatalogMediaUploadRequest]) (*connect.Response[adminv1.ConfirmCatalogMediaUploadResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUploadId() == "" {
		return nil, connectErrorInvalid("upload_id is required")
	}
	resp, err := h.bookingClient.StaffConfirmCatalogMediaUpload(ctx, &bookingv1.StaffConfirmCatalogMediaUploadRequest{
		UploadId: req.Msg.GetUploadId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	// Return the raw CDN URL: the console persists this verbatim on the next
	// category/banner upsert, and previews it through the /cdn proxy on read.
	return connect.NewResponse(&adminv1.ConfirmCatalogMediaUploadResponse{
		ImageUrl: resp.GetImageUrl(),
	}), nil
}
