package client

import (
	"context"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	userv1 "github.com/neosenth/vihi-gen-go/user/v1"
	"github.com/neosenth/vihi-gen-go/user/v1/userv1connect"
)

type UserClient struct {
	serviceName string
	baseURL     string
	http        connect.HTTPClient
	client      userv1connect.InternalUserServiceClient
}

func NewUserClient(baseURL, serviceName string, httpClient connect.HTTPClient) *UserClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &UserClient{
		serviceName: serviceName,
		baseURL:     strings.TrimRight(baseURL, "/"),
		http:        httpClient,
		client:      userv1connect.NewInternalUserServiceClient(httpClient, baseURL),
	}
}

func (c *UserClient) GetUser(ctx context.Context, userID string) (*userv1.InternalUser, error) {
	req := connect.NewRequest(&userv1.GetUserRequest{Id: userID})
	c.decorate(req)
	resp, err := c.client.GetUser(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetUser(), nil
}

func (c *UserClient) GetUsersBatch(ctx context.Context, ids []string) ([]*userv1.InternalUser, error) {
	req := connect.NewRequest(&userv1.GetUsersBatchRequest{Ids: ids})
	c.decorate(req)
	resp, err := c.client.GetUsersBatch(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetUsers(), nil
}

func (c *UserClient) ListUsersForStaff(ctx context.Context, reqMsg *userv1.ListUsersForStaffRequest) (*userv1.ListUsersForStaffResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.ListUsersForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) SetUserBanState(ctx context.Context, reqMsg *userv1.SetUserBanStateRequest) (*userv1.SetUserBanStateResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.SetUserBanState(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) RevokeUserSessionsForStaff(ctx context.Context, reqMsg *userv1.RevokeUserSessionsForStaffRequest) (*userv1.RevokeUserSessionsForStaffResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.RevokeUserSessionsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) GetStatsForStaff(ctx context.Context) (*userv1.GetUserStatsForStaffResponse, error) {
	req := connect.NewRequest(&userv1.GetUserStatsForStaffRequest{})
	c.decorate(req)
	resp, err := c.client.GetUserStatsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) GetAppUpdatePolicies(ctx context.Context) (*userv1.GetAppUpdatePoliciesResponse, error) {
	req := connect.NewRequest(&userv1.GetAppUpdatePoliciesRequest{})
	c.decorate(req)
	resp, err := c.client.GetAppUpdatePolicies(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) UpsertAppUpdatePolicy(ctx context.Context, reqMsg *userv1.UpsertAppUpdatePolicyRequest) (*userv1.UpsertAppUpdatePolicyResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.UpsertAppUpdatePolicy(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffListProviders(ctx context.Context, reqMsg *userv1.StaffListProvidersRequest) (*userv1.StaffListProvidersResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffListProviders(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffGetProvider(ctx context.Context, reqMsg *userv1.StaffGetProviderRequest) (*userv1.StaffGetProviderResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffGetProvider(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffModerateProvider(ctx context.Context, reqMsg *userv1.StaffModerateProviderRequest) (*userv1.StaffModerateProviderResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffModerateProvider(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffSetAcceptingBookings(ctx context.Context, reqMsg *userv1.StaffSetAcceptingBookingsRequest) (*userv1.StaffSetAcceptingBookingsResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffSetAcceptingBookings(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffListProviderPackages(ctx context.Context, reqMsg *userv1.StaffListProviderPackagesRequest) (*userv1.StaffListProviderPackagesResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffListProviderPackages(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffUpsertServicePackage(ctx context.Context, reqMsg *userv1.StaffUpsertServicePackageRequest) (*userv1.StaffUpsertServicePackageResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffUpsertServicePackage(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffDeleteServicePackage(ctx context.Context, reqMsg *userv1.StaffDeleteServicePackageRequest) (*userv1.StaffDeleteServicePackageResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffDeleteServicePackage(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffListServedAreas(ctx context.Context, reqMsg *userv1.StaffListServedAreasRequest) (*userv1.StaffListServedAreasResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffListServedAreas(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffUpsertServedArea(ctx context.Context, reqMsg *userv1.StaffUpsertServedAreaRequest) (*userv1.StaffUpsertServedAreaResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffUpsertServedArea(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) StaffDeactivateServedArea(ctx context.Context, reqMsg *userv1.StaffDeactivateServedAreaRequest) (*userv1.StaffDeactivateServedAreaResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.StaffDeactivateServedArea(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
