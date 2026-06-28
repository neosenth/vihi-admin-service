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
	verificationClient *client.VerificationClient
	interactionClient  *client.InteractionClient
}

func NewMetricsHandler(
	svc *service.Service,
	userClient *client.UserClient,
	contentClient *client.ContentClient,
	verificationClient *client.VerificationClient,
	interactionClient *client.InteractionClient,
) *MetricsHandler {
	return &MetricsHandler{
		service:            svc,
		userClient:         userClient,
		contentClient:      contentClient,
		verificationClient: verificationClient,
		interactionClient:  interactionClient,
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
			PendingVerificationAttempts: pending.GetPagination().GetTotalItems(),
		},
	}), nil
}

// GetGuestFunnel proxies the interaction-service guest-funnel aggregate into the
// admin console. Gated to the same metrics-viewing roles as the overview.
func (h *MetricsHandler) GetGuestFunnel(ctx context.Context, req *connect.Request[adminv1.GetGuestFunnelRequest]) (*connect.Response[adminv1.GetGuestFunnelResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}

	funnel, err := h.interactionClient.GetGuestFunnel(ctx, req.Msg.GetFromUnix(), req.Msg.GetToUnix())
	if err != nil {
		return nil, toConnectError(err)
	}

	stages := make([]*adminv1.GuestFunnelStage, len(funnel.GetStages()))
	for i, st := range funnel.GetStages() {
		stages[i] = &adminv1.GuestFunnelStage{
			EventName:     st.GetEventName(),
			EventCount:    st.GetEventCount(),
			UniqueDevices: st.GetUniqueDevices(),
		}
	}

	return connect.NewResponse(&adminv1.GetGuestFunnelResponse{
		Funnel: &adminv1.GuestFunnel{
			Stages:           stages,
			TotalDevices:     funnel.GetTotalDevices(),
			ConvertedDevices: funnel.GetConvertedDevices(),
			WindowFromUnix:   funnel.GetWindowFromUnix(),
			WindowToUnix:     funnel.GetWindowToUnix(),
		},
	}), nil
}
