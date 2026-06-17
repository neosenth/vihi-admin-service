package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	gigv1 "git.xsenth.com/neosenth/vihi-gen-go/gig/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/gig/v1/gigv1connect"
)

type GigClient struct {
	serviceName string
	client      gigv1connect.InternalGigServiceClient
}

func NewGigClient(baseURL, serviceName string, httpClient connect.HTTPClient) *GigClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &GigClient{
		serviceName: serviceName,
		client:      gigv1connect.NewInternalGigServiceClient(httpClient, baseURL),
	}
}

func (c *GigClient) ListForReview(ctx context.Context, msg *gigv1.ListGigsForReviewRequest) (*gigv1.ListGigsForReviewResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ListGigsForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *GigClient) GetForReview(ctx context.Context, gigID string) (*gigv1.GigForReview, error) {
	req := connect.NewRequest(&gigv1.GetGigForReviewRequest{GigId: gigID})
	c.decorate(req)
	resp, err := c.client.GetGigForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetGig(), nil
}

func (c *GigClient) CancelForStaff(ctx context.Context, msg *gigv1.CancelGigForStaffRequest) (*gigv1.CancelGigForStaffResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.CancelGigForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *GigClient) ResolveDisputeForStaff(ctx context.Context, msg *gigv1.ResolveDisputeForStaffRequest) (*gigv1.ResolveDisputeForStaffResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ResolveDisputeForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *GigClient) CancelInFlightGigsForStaff(ctx context.Context, msg *gigv1.CancelInFlightGigsForStaffRequest) (*gigv1.CancelInFlightGigsForStaffResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.CancelInFlightGigsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *GigClient) GetStatsForStaff(ctx context.Context) (*gigv1.GetGigStatsForStaffResponse, error) {
	req := connect.NewRequest(&gigv1.GetGigStatsForStaffRequest{})
	c.decorate(req)
	resp, err := c.client.GetGigStatsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// CountByUser returns how many gigs belong to a user (as client), using a
// minimal page-size-1 review listing and reading the total from pagination.
func (c *GigClient) CountByUser(ctx context.Context, userID string) (int64, error) {
	req := connect.NewRequest(&gigv1.ListGigsForReviewRequest{
		UserId:     userID,
		Pagination: &commonv1.PaginationRequest{Page: 1, PageSize: 1},
	})
	c.decorate(req)
	resp, err := c.client.ListGigsForReview(ctx, req)
	if err != nil {
		return 0, err
	}
	return resp.Msg.GetPagination().GetTotalItems(), nil
}

func (c *GigClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
