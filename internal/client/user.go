package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/user/v1/userv1connect"
)

type UserClient struct {
	serviceName string
	client      userv1connect.InternalUserServiceClient
}

func NewUserClient(baseURL, serviceName string, httpClient connect.HTTPClient) *UserClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &UserClient{
		serviceName: serviceName,
		client:      userv1connect.NewInternalUserServiceClient(httpClient, baseURL),
	}
}

func (c *UserClient) VerifyPasswordForStaff(ctx context.Context, email, password string) (*userv1.VerifyPasswordForStaffResponse, error) {
	req := connect.NewRequest(&userv1.VerifyPasswordForStaffRequest{Email: email, Password: password})
	c.decorate(req)
	resp, err := c.client.VerifyPasswordForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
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

func (c *UserClient) ListUsersForStaff(ctx context.Context, reqMsg *userv1.ListUsersForStaffRequest) (*userv1.ListUsersForStaffResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.ListUsersForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *UserClient) SetUserRole(ctx context.Context, reqMsg *userv1.SetUserRoleRequest) (*userv1.SetUserRoleResponse, error) {
	req := connect.NewRequest(reqMsg)
	c.decorate(req)
	resp, err := c.client.SetUserRole(ctx, req)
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

func (c *UserClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
