package handler

import (
	"context"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	verificationv1 "git.xsenth.com/neosenth/vihi-gen-go/verification/v1"
)

type MetricsHandler struct {
	service            *service.Service
	userClient         *client.UserClient
	contentClient      *client.ContentClient
	gigClient          *client.GigClient
	verificationClient *client.VerificationClient
}

func NewMetricsHandler(
	svc *service.Service,
	userClient *client.UserClient,
	contentClient *client.ContentClient,
	gigClient *client.GigClient,
	verificationClient *client.VerificationClient,
) *MetricsHandler {
	return &MetricsHandler{
		service:            svc,
		userClient:         userClient,
		contentClient:      contentClient,
		gigClient:          gigClient,
		verificationClient: verificationClient,
	}
}

var _ adminv1connect.AdminMetricsServiceHandler = (*MetricsHandler)(nil)

func (h *MetricsHandler) GetPlatformOverview(ctx context.Context, req *connect.Request[adminv1.GetPlatformOverviewRequest]) (*connect.Response[adminv1.GetPlatformOverviewResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}

	userStats, err := h.userClient.GetStatsForStaff(ctx)
	if err != nil {
		return nil, toConnectError(err)
	}
	contentStats, err := h.contentClient.GetStatsForStaff(ctx)
	if err != nil {
		return nil, toConnectError(err)
	}
	gigStats, err := h.gigClient.GetStatsForStaff(ctx)
	if err != nil {
		return nil, toConnectError(err)
	}
	pending, err := h.verificationClient.ListAttempts(ctx, &verificationv1.ListVerificationAttemptsForReviewRequest{
		Status: verificationv1.VerificationStatus_VERIFICATION_STATUS_PENDING,
		Pagination: &commonv1.PaginationRequest{
			Page:     1,
			PageSize: 1,
		},
	})
	if err != nil {
		return nil, toConnectError(err)
	}

	return connect.NewResponse(&adminv1.GetPlatformOverviewResponse{
		Overview: &adminv1.PlatformOverview{
			TotalUsers:                  userStats.GetTotalUsers(),
			NewUsers_24H:                userStats.GetNewUsers_24H(),
			BannedUsers:                 userStats.GetBannedUsers(),
			ContentPosts_24H:            contentStats.GetContentPosts_24H(),
			GigPosts_24H:                gigStats.GetGigPosts_24H(),
			PendingVerificationAttempts: pending.GetPagination().GetTotalItems(),
		},
	}), nil
}
