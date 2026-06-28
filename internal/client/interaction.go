package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	interactionv1 "git.xsenth.com/neosenth/vihi-gen-go/interaction/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/interaction/v1/interactionv1connect"
)

type InteractionClient struct {
	serviceName string
	client      interactionv1connect.InternalInteractionServiceClient
}

func NewInteractionClient(baseURL, serviceName string, httpClient connect.HTTPClient) *InteractionClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &InteractionClient{
		serviceName: serviceName,
		client:      interactionv1connect.NewInternalInteractionServiceClient(httpClient, baseURL),
	}
}

// GetGuestFunnel fetches the aggregated guest funnel for the given window.
func (c *InteractionClient) GetGuestFunnel(ctx context.Context, fromUnix, toUnix int64) (*interactionv1.GetGuestFunnelResponse, error) {
	req := connect.NewRequest(&interactionv1.GetGuestFunnelRequest{
		FromUnix: fromUnix,
		ToUnix:   toUnix,
	})
	c.decorate(req)
	resp, err := c.client.GetGuestFunnel(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *InteractionClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
