package handler

import (
	"context"
	"strings"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
	paymentv1 "git.xsenth.com/neosenth/vihi-gen-go/payment/v1"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	verificationv1 "git.xsenth.com/neosenth/vihi-gen-go/verification/v1"
)

// CatalogHandler implements admin.v1.AdminCatalogService. Category management is
// backed by booking-service (curated taxonomy); provider moderation is backed by
// user-service (provider profiles).
type CatalogHandler struct {
	service            *service.Service
	bookingClient      *client.BookingClient
	userClient         *client.UserClient
	paymentClient      *client.PaymentClient
	verificationClient *client.VerificationClient
	media              *MediaProxy
}

func NewCatalogHandler(svc *service.Service, bookingClient *client.BookingClient, userClient *client.UserClient, paymentClient *client.PaymentClient, verificationClient *client.VerificationClient, media *MediaProxy) *CatalogHandler {
	return &CatalogHandler{
		service:            svc,
		bookingClient:      bookingClient,
		userClient:         userClient,
		paymentClient:      paymentClient,
		verificationClient: verificationClient,
		media:              media,
	}
}

var _ adminv1connect.AdminCatalogServiceHandler = (*CatalogHandler)(nil)

func (h *CatalogHandler) ListServiceCategories(ctx context.Context, req *connect.Request[adminv1.ListServiceCategoriesRequest]) (*connect.Response[adminv1.ListServiceCategoriesResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.bookingClient.StaffListServiceCategories(ctx, &bookingv1.StaffListServiceCategoriesRequest{})
	if err != nil {
		return nil, toConnectError(err)
	}
	categories := make([]*adminv1.AdminServiceCategory, 0, len(resp.GetCategories()))
	for _, cat := range resp.GetCategories() {
		admin := h.bookingCategoryToAdmin(cat)
		if admin == nil {
			continue
		}
		if req.Msg.GetActiveOnly() && !admin.GetActive() {
			continue
		}
		categories = append(categories, admin)
	}
	// Pagination is not supported by the booking staff RPC; the curated taxonomy
	// is small, so return the full list and echo the request token unchanged.
	return connect.NewResponse(&adminv1.ListServiceCategoriesResponse{
		Categories: categories,
	}), nil
}

func (h *CatalogHandler) UpsertServiceCategory(ctx context.Context, req *connect.Request[adminv1.UpsertServiceCategoryRequest]) (*connect.Response[adminv1.UpsertServiceCategoryResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetCategory() == nil {
		return nil, connectErrorInvalid("category is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.StaffUpsertServiceCategory(ctx, &bookingv1.StaffUpsertServiceCategoryRequest{
		Category: h.adminCategoryToBooking(req.Msg.GetCategory()),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.bookingCategoryToAdmin(resp.GetCategory())
	create := req.Msg.GetCategory().GetCategoryId() == ""
	action := "service_category.update"
	if create {
		action = "service_category.create"
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "service_category",
		TargetID:   saved.GetCategoryId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"slug":          saved.GetSlug(),
			"name":          saved.GetName(),
			"parent_id":     saved.GetParentId(),
			"sort_order":    saved.GetSortOrder(),
			"active":        saved.GetActive(),
			"icon":          saved.GetIcon(),
			"image_url":     saved.GetImageUrl(),
			"tagline":       saved.GetTagline(),
			"booking_style": saved.GetBookingStyle(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpsertServiceCategoryResponse{Category: saved}), nil
}

func (h *CatalogHandler) DeactivateCategory(ctx context.Context, req *connect.Request[adminv1.DeactivateCategoryRequest]) (*connect.Response[adminv1.DeactivateCategoryResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetCategoryId() == "" {
		return nil, connectErrorInvalid("category_id is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.StaffDeactivateServiceCategory(ctx, &bookingv1.StaffDeactivateServiceCategoryRequest{
		CategoryId: req.Msg.GetCategoryId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.bookingCategoryToAdmin(resp.GetCategory())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "service_category.deactivate",
		TargetType: "service_category",
		TargetID:   req.Msg.GetCategoryId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"active": saved.GetActive(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.DeactivateCategoryResponse{Category: saved}), nil
}

// ---- Standardized catalog items (package-types + combos) -------------------

// rewriteItemMedia rewrites a catalog item's image_url to the same-origin /cdn
// proxy for preview (mutates + returns the item).
func (h *CatalogHandler) rewriteItemMedia(it *bookingv1.CatalogItem) *bookingv1.CatalogItem {
	if it == nil {
		return nil
	}
	it.ImageUrl = h.media.RewriteURL(it.GetImageUrl())
	return it
}

func (h *CatalogHandler) ListCatalogItems(ctx context.Context, req *connect.Request[adminv1.ListCatalogItemsRequest]) (*connect.Response[adminv1.ListCatalogItemsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.bookingClient.StaffListCatalogItems(ctx, &bookingv1.StaffListCatalogItemsRequest{
		SubcategoryId: req.Msg.GetSubcategoryId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	items := resp.GetItems()
	for _, it := range items {
		h.rewriteItemMedia(it)
	}
	return connect.NewResponse(&adminv1.ListCatalogItemsResponse{Items: items}), nil
}

func (h *CatalogHandler) UpsertCatalogItem(ctx context.Context, req *connect.Request[adminv1.UpsertCatalogItemRequest]) (*connect.Response[adminv1.UpsertCatalogItemResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	in := req.Msg.GetItem()
	if in == nil {
		return nil, connectErrorInvalid("item is required")
	}
	// Persist the raw CDN url; the console previews via /cdn, so unrewrite first.
	in.ImageUrl = h.media.UnrewriteURL(in.GetImageUrl())
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.StaffUpsertCatalogItem(ctx, &bookingv1.StaffUpsertCatalogItemRequest{Item: in})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.rewriteItemMedia(resp.GetItem())
	action := "catalog_item.update"
	if req.Msg.GetItem().GetId() == "" {
		action = "catalog_item.create"
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "catalog_item",
		TargetID:   saved.GetId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"subcategory_id":  saved.GetSubcategoryId(),
			"kind":            saved.GetKind(),
			"name":            saved.GetName(),
			"suggested_price": saved.GetSuggestedPriceMinor(),
			"min_price":       saved.GetMinPriceMinor(),
			"max_price":       saved.GetMaxPriceMinor(),
			"active":          saved.GetActive(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpsertCatalogItemResponse{Item: saved}), nil
}

func (h *CatalogHandler) DeactivateCatalogItem(ctx context.Context, req *connect.Request[adminv1.DeactivateCatalogItemRequest]) (*connect.Response[adminv1.DeactivateCatalogItemResponse], error) {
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
	resp, err := h.bookingClient.StaffDeactivateCatalogItem(ctx, &bookingv1.StaffDeactivateCatalogItemRequest{Id: req.Msg.GetId()})
	if err != nil {
		return nil, toConnectError(err)
	}
	saved := h.rewriteItemMedia(resp.GetItem())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "catalog_item.deactivate",
		TargetType: "catalog_item",
		TargetID:   req.Msg.GetId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After:      map[string]any{"active": saved.GetActive()},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.DeactivateCatalogItemResponse{Item: saved}), nil
}

func (h *CatalogHandler) ListProvidersForReview(ctx context.Context, req *connect.Request[adminv1.ListProvidersForReviewRequest]) (*connect.Response[adminv1.ListProvidersForReviewResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.userClient.StaffListProviders(ctx, &userv1.StaffListProvidersRequest{
		Query:        req.Msg.GetQuery(),
		StatusFilter: req.Msg.GetStatusFilter(),
		Pagination:   req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	providers := make([]*adminv1.AdminProviderSummary, 0, len(resp.GetProviders()))
	for _, p := range resp.GetProviders() {
		providers = append(providers, h.providerToAdmin(p))
	}
	h.enrichProviderStats(ctx, providers)
	return connect.NewResponse(&adminv1.ListProvidersForReviewResponse{
		Providers:  providers,
		Pagination: resp.GetPagination(),
	}), nil
}

func (h *CatalogHandler) GetProviderDetail(ctx context.Context, req *connect.Request[adminv1.GetProviderDetailRequest]) (*connect.Response[adminv1.GetProviderDetailResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	resp, err := h.userClient.StaffGetProvider(ctx, &userv1.StaffGetProviderRequest{UserId: req.Msg.GetUserId()})
	if err != nil {
		return nil, toConnectError(err)
	}
	provider := h.providerToAdmin(resp.GetProvider())
	h.enrichProviderStats(ctx, []*adminv1.AdminProviderSummary{provider})
	verification := h.providerVerification(ctx, req.Msg.GetUserId())
	return connect.NewResponse(&adminv1.GetProviderDetailResponse{Provider: provider, Verification: verification}), nil
}

func (h *CatalogHandler) ModerateProviderProfile(ctx context.Context, req *connect.Request[adminv1.ModerateProviderProfileRequest]) (*connect.Response[adminv1.ModerateProviderProfileResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	if req.Msg.GetAction() == "" {
		return nil, connectErrorInvalid("action is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.StaffModerateProvider(ctx, &userv1.StaffModerateProviderRequest{
		UserId: req.Msg.GetUserId(),
		Action: req.Msg.GetAction(),
		Reason: reasonText,
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	provider := h.providerToAdmin(resp.GetProvider())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "provider.moderate",
		TargetType: "provider",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"action":          req.Msg.GetAction(),
			"provider_status": provider.GetProviderStatus(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ModerateProviderProfileResponse{Provider: provider}), nil
}

// SetProviderAcceptingBookings toggles a provider's real-time availability from
// the console (e.g. take a provider offline without suspending them).
func (h *CatalogHandler) SetProviderAcceptingBookings(ctx context.Context, req *connect.Request[adminv1.SetProviderAcceptingBookingsRequest]) (*connect.Response[adminv1.SetProviderAcceptingBookingsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.StaffSetAcceptingBookings(ctx, &userv1.StaffSetAcceptingBookingsRequest{
		UserId:            req.Msg.GetUserId(),
		AcceptingBookings: req.Msg.GetAcceptingBookings(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	provider := h.providerToAdmin(resp.GetProvider())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "provider.set_accepting_bookings",
		TargetType: "provider",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"accepting_bookings": req.Msg.GetAcceptingBookings(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.SetProviderAcceptingBookingsResponse{Provider: provider}), nil
}

// ListProviderPackages returns all (active + inactive) service packages for a
// provider so an admin can manage their catalogue. Read-tier roles allowed.
func (h *CatalogHandler) ListProviderPackages(ctx context.Context, req *connect.Request[adminv1.ListProviderPackagesRequest]) (*connect.Response[adminv1.ListProviderPackagesResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	resp, err := h.userClient.StaffListProviderPackages(ctx, &userv1.StaffListProviderPackagesRequest{
		UserId: req.Msg.GetUserId(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ListProviderPackagesResponse{Packages: resp.GetPackages()}), nil
}

// UpsertProviderPackage creates or edits a provider's service package on their
// behalf (admin-curated catalogue). Write-tier roles + audit.
func (h *CatalogHandler) UpsertProviderPackage(ctx context.Context, req *connect.Request[adminv1.UpsertProviderPackageRequest]) (*connect.Response[adminv1.UpsertProviderPackageResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	if req.Msg.GetServicePackage() == nil {
		return nil, connectErrorInvalid("service_package is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.userClient.StaffUpsertServicePackage(ctx, &userv1.StaffUpsertServicePackageRequest{
		UserId:         req.Msg.GetUserId(),
		ServicePackage: req.Msg.GetServicePackage(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	pkg := resp.GetServicePackage()
	action := "provider_package.update"
	if req.Msg.GetServicePackage().GetId() == "" {
		action = "provider_package.create"
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "provider_package",
		TargetID:   pkg.GetId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"provider_id":      req.Msg.GetUserId(),
			"title":            pkg.GetTitle(),
			"price_minor":      pkg.GetPriceMinor(),
			"duration_minutes": pkg.GetDurationMinutes(),
			"active":           pkg.GetActive(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.UpsertProviderPackageResponse{ServicePackage: pkg}), nil
}

// DeleteProviderPackage removes a provider's service package. Write-tier + audit.
func (h *CatalogHandler) DeleteProviderPackage(ctx context.Context, req *connect.Request[adminv1.DeleteProviderPackageRequest]) (*connect.Response[adminv1.DeleteProviderPackageResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator); err != nil {
		return nil, toConnectError(err)
	}
	if req.Msg.GetUserId() == "" {
		return nil, connectErrorInvalid("user_id is required")
	}
	if req.Msg.GetPackageId() == "" {
		return nil, connectErrorInvalid("package_id is required")
	}
	reasonCode, reasonText, requestID := mutationParts(req.Msg.GetReason())
	if _, err := h.userClient.StaffDeleteServicePackage(ctx, &userv1.StaffDeleteServicePackageRequest{
		UserId:    req.Msg.GetUserId(),
		PackageId: req.Msg.GetPackageId(),
	}); err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "provider_package.delete",
		TargetType: "provider_package",
		TargetID:   req.Msg.GetPackageId(),
		ReasonCode: reasonCode,
		Reason:     reasonText,
		After: map[string]any{
			"provider_id": req.Msg.GetUserId(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.DeleteProviderPackageResponse{}), nil
}

func (h *CatalogHandler) providerToAdmin(p *userv1.StaffProviderSummary) *adminv1.AdminProviderSummary {
	if p == nil {
		return nil
	}
	return &adminv1.AdminProviderSummary{
		UserId:                 p.GetUserId(),
		DisplayName:            p.GetDisplayName(),
		AvatarUrl:              h.media.RewriteURL(p.GetAvatarUrl()),
		Headline:               p.GetHeadline(),
		CategoryIds:            p.GetCategoryIds(),
		ProviderStatus:         p.GetProviderStatus(),
		PayoutAccountStatus:    p.GetPayoutAccountStatus(),
		AvgRating:              p.GetAvgRating(),
		CompletedBookingsCount: p.GetCompletedBookingsCount(),
		ServiceArea:            p.GetServiceArea(),
		BioLong:                p.GetBioLong(),
		AcceptingBookings:      p.GetAcceptingBookings(),
		StatusReason:           p.GetStatusReason(),
		RejectionCount:         p.GetRejectionCount(),
	}
}

// providerVerification cross-calls verification-service for the applicant's
// identity-verification state (best-effort). Returns an "unavailable" stub when
// the lookup fails, so provider review never hard-depends on verification-service.
func (h *CatalogHandler) providerVerification(ctx context.Context, userID string) *adminv1.ProviderVerificationSummary {
	if h.verificationClient == nil {
		return &adminv1.ProviderVerificationSummary{Available: false}
	}
	s, err := h.verificationClient.GetSummary(ctx, userID)
	if err != nil || s == nil {
		return &adminv1.ProviderVerificationSummary{Available: false}
	}
	verified := func(st verificationv1.VerificationStatus) bool {
		return st == verificationv1.VerificationStatus_VERIFICATION_STATUS_VERIFIED
	}
	selfie := verified(s.GetSelfieStatus())
	govID := verified(s.GetGovernmentIdStatus())
	badge := "none"
	switch {
	case govID:
		badge = "government_id_verified"
	case selfie:
		badge = "selfie_verified"
	}
	return &adminv1.ProviderVerificationSummary{
		SelfieVerified:        selfie,
		GovernmentIdVerified:  govID,
		SelfieAttemptId:       s.GetSelfieAttemptId(),
		GovernmentIdAttemptId: s.GetGovernmentIdAttemptId(),
		BadgeState:            badge,
		Available:             true,
	}
}

// enrichProviderStats overlays truth-in-data onto the provider summaries: the
// user-service summary hard-codes avg_rating/total_reviews to zero, mirrors a
// completed-bookings count that drifts, and reduces payout status to a
// payout_ready bool. We batch-read the authoritative aggregates from
// booking-service (ratings + completed bookings) and payment-service (payout
// account state) and merge them in place. Cross-service reads are best-effort:
// if either dependency is down we keep the upstream placeholders rather than
// failing the whole list.
func (h *CatalogHandler) enrichProviderStats(ctx context.Context, providers []*adminv1.AdminProviderSummary) {
	if len(providers) == 0 {
		return
	}
	ids := make([]string, 0, len(providers))
	for _, p := range providers {
		if p != nil && p.GetUserId() != "" {
			ids = append(ids, p.GetUserId())
		}
	}
	if len(ids) == 0 {
		return
	}

	if h.bookingClient != nil {
		if stats, err := h.bookingClient.GetProviderStats(ctx, &bookingv1.GetProviderStatsRequest{ProviderIds: ids}); err == nil {
			byID := make(map[string]*bookingv1.ProviderStats, len(stats.GetStats()))
			for _, s := range stats.GetStats() {
				byID[s.GetProviderId()] = s
			}
			for _, p := range providers {
				if s, ok := byID[p.GetUserId()]; ok {
					p.AvgRating = float64(s.GetAvgRating())
					p.TotalReviews = s.GetTotalReviews()
					p.CompletedBookingsCount = s.GetCompletedBookings()
				}
			}
		}
	}

	if h.paymentClient != nil {
		if accts, err := h.paymentClient.GetPayoutAccountStatuses(ctx, &paymentv1.GetPayoutAccountStatusesRequest{UserIds: ids}); err == nil {
			byID := make(map[string]paymentv1.PayoutAccountStatus, len(accts.GetAccounts()))
			for _, a := range accts.GetAccounts() {
				byID[a.GetUserId()] = a.GetStatus()
			}
			for _, p := range providers {
				if st, ok := byID[p.GetUserId()]; ok {
					p.PayoutAccountStatus = payoutAccountStatusString(st)
				}
			}
		}
	}
}

// payoutAccountStatusString maps the payment-service payout-account enum to the
// lowercase string convention the console expects (matching user-service's
// staffPayoutAccountStatusString output).
func payoutAccountStatusString(st paymentv1.PayoutAccountStatus) string {
	switch st {
	case paymentv1.PayoutAccountStatus_PAYOUT_ACCOUNT_STATUS_ONBOARDING:
		return "onboarding"
	case paymentv1.PayoutAccountStatus_PAYOUT_ACCOUNT_STATUS_ACTIVE:
		return "active"
	case paymentv1.PayoutAccountStatus_PAYOUT_ACCOUNT_STATUS_SUSPENDED:
		return "suspended"
	default:
		return "none"
	}
}

// bookingStyleToString maps the booking BookingStyle enum to the admin string.
func bookingStyleToString(s bookingv1.BookingStyle) string {
	switch s {
	case bookingv1.BookingStyle_BOOKING_STYLE_INSTANT_SLOT:
		return "INSTANT_SLOT"
	default:
		return ""
	}
}

// bookingStyleFromString maps an admin booking_style string to the enum.
func bookingStyleFromString(s string) bookingv1.BookingStyle {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "INSTANT_SLOT":
		return bookingv1.BookingStyle_BOOKING_STYLE_INSTANT_SLOT
	default:
		return bookingv1.BookingStyle_BOOKING_STYLE_UNSPECIFIED
	}
}

func (h *CatalogHandler) bookingCategoryToAdmin(cat *bookingv1.ServiceCategory) *adminv1.AdminServiceCategory {
	if cat == nil {
		return nil
	}
	return &adminv1.AdminServiceCategory{
		CategoryId:   cat.GetId(),
		ParentId:     cat.GetParentId(),
		Slug:         cat.GetSlug(),
		Name:         cat.GetName(),
		SortOrder:    cat.GetSortOrder(),
		Active:       cat.GetActive(),
		Icon:         cat.GetIcon(),
		ImageUrl:     h.media.RewriteURL(cat.GetImageUrl()), // preview via same-origin /cdn
		Tagline:      cat.GetTagline(),
		BookingStyle: bookingStyleToString(cat.GetBookingStyle()),
	}
}

// adminCategoryToBooking maps the admin-facing shape onto the booking
// ServiceCategory. booking-service preserves any field sent empty on update
// (COALESCE), so the console can omit the image to keep the curated one.
func (h *CatalogHandler) adminCategoryToBooking(cat *adminv1.AdminServiceCategory) *bookingv1.ServiceCategory {
	if cat == nil {
		return nil
	}
	return &bookingv1.ServiceCategory{
		Id:           cat.GetCategoryId(),
		ParentId:     cat.GetParentId(),
		Slug:         cat.GetSlug(),
		Name:         cat.GetName(),
		SortOrder:    cat.GetSortOrder(),
		Active:       cat.GetActive(),
		Icon:         cat.GetIcon(),
		ImageUrl:     h.media.UnrewriteURL(cat.GetImageUrl()), // persist canonical CDN URL
		Tagline:      cat.GetTagline(),
		BookingStyle: bookingStyleFromString(cat.GetBookingStyle()),
	}
}
