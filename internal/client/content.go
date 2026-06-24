package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	contentv1 "git.xsenth.com/neosenth/vihi-gen-go/content/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/content/v1/contentv1connect"
)

type ContentClient struct {
	serviceName string
	client      contentv1connect.InternalContentServiceClient
}

func NewContentClient(baseURL, serviceName string, httpClient connect.HTTPClient) *ContentClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &ContentClient{
		serviceName: serviceName,
		client:      contentv1connect.NewInternalContentServiceClient(httpClient, baseURL),
	}
}

func (c *ContentClient) ListForReview(ctx context.Context, msg *contentv1.ListContentForReviewRequest) (*contentv1.ListContentForReviewResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ListContentForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// BatchGetByIds resolves full content (incl. hero media) for a set of content
// ids — used to attach thumbnails to content rows.
func (c *ContentClient) BatchGetByIds(ctx context.Context, contentIDs []string) ([]*contentv1.Content, error) {
	req := connect.NewRequest(&contentv1.BatchGetContentsByIdsRequest{ContentIds: contentIDs})
	c.decorate(req)
	resp, err := c.client.BatchGetContentsByIds(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetItems(), nil
}

func (c *ContentClient) GetForReview(ctx context.Context, contentID string) (*contentv1.ContentForReview, error) {
	req := connect.NewRequest(&contentv1.GetContentForReviewRequest{ContentId: contentID})
	c.decorate(req)
	resp, err := c.client.GetContentForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetContent(), nil
}

func (c *ContentClient) SetModerationState(ctx context.Context, msg *contentv1.SetContentModerationStateRequest) (*contentv1.SetContentModerationStateResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.SetContentModerationState(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *ContentClient) GetStatsForStaff(ctx context.Context) (*contentv1.GetContentStatsForStaffResponse, error) {
	req := connect.NewRequest(&contentv1.GetContentStatsForStaffRequest{})
	c.decorate(req)
	resp, err := c.client.GetContentStatsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// CountByCreator returns how many content items a creator has, using a minimal
// page-size-1 review listing and reading the total from pagination.
func (c *ContentClient) CountByCreator(ctx context.Context, creatorID string) (int64, error) {
	req := connect.NewRequest(&contentv1.ListContentForReviewRequest{
		CreatorId:  creatorID,
		Pagination: &commonv1.PaginationRequest{Page: 1, PageSize: 1},
	})
	c.decorate(req)
	resp, err := c.client.ListContentForReview(ctx, req)
	if err != nil {
		return 0, err
	}
	return resp.Msg.GetPagination().GetTotalItems(), nil
}

func (c *ContentClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
