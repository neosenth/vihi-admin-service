package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/booking/v1/bookingv1connect"
)

// BookingClient talks to booking.v1.InternalBookingService, which is served by
// the gig-service deployment (booking/v1 lives in gig-service).
type BookingClient struct {
	serviceName string
	client      bookingv1connect.InternalBookingServiceClient
}

func NewBookingClient(baseURL, serviceName string, httpClient connect.HTTPClient) *BookingClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &BookingClient{
		serviceName: serviceName,
		client:      bookingv1connect.NewInternalBookingServiceClient(httpClient, baseURL),
	}
}

func (c *BookingClient) ResolveDispute(ctx context.Context, msg *bookingv1.ResolveBookingDisputeRequest) (*bookingv1.ResolveBookingDisputeResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ResolveBookingDispute(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) CancelInFlightForStaff(ctx context.Context, msg *bookingv1.CancelInFlightBookingsForStaffRequest) (*bookingv1.CancelInFlightBookingsForStaffResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.CancelInFlightBookingsForStaff(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
