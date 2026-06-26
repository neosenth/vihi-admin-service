package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/booking/v1/bookingv1connect"
)

// BookingClient talks to booking.v1.InternalBookingService, which is served by
// the booking-service deployment.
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

func (c *BookingClient) StaffListServiceCategories(ctx context.Context, msg *bookingv1.StaffListServiceCategoriesRequest) (*bookingv1.StaffListServiceCategoriesResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffListServiceCategories(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffUpsertServiceCategory(ctx context.Context, msg *bookingv1.StaffUpsertServiceCategoryRequest) (*bookingv1.StaffUpsertServiceCategoryResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffUpsertServiceCategory(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffDeactivateServiceCategory(ctx context.Context, msg *bookingv1.StaffDeactivateServiceCategoryRequest) (*bookingv1.StaffDeactivateServiceCategoryResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffDeactivateServiceCategory(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffListCatalogItems(ctx context.Context, msg *bookingv1.StaffListCatalogItemsRequest) (*bookingv1.StaffListCatalogItemsResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffListCatalogItems(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffUpsertCatalogItem(ctx context.Context, msg *bookingv1.StaffUpsertCatalogItemRequest) (*bookingv1.StaffUpsertCatalogItemResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffUpsertCatalogItem(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffDeactivateCatalogItem(ctx context.Context, msg *bookingv1.StaffDeactivateCatalogItemRequest) (*bookingv1.StaffDeactivateCatalogItemResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffDeactivateCatalogItem(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffListHomeBanners(ctx context.Context, msg *bookingv1.StaffListHomeBannersRequest) (*bookingv1.StaffListHomeBannersResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffListHomeBanners(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffUpsertHomeBanner(ctx context.Context, msg *bookingv1.StaffUpsertHomeBannerRequest) (*bookingv1.StaffUpsertHomeBannerResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffUpsertHomeBanner(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffDeactivateHomeBanner(ctx context.Context, msg *bookingv1.StaffDeactivateHomeBannerRequest) (*bookingv1.StaffDeactivateHomeBannerResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffDeactivateHomeBanner(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffInitiateCatalogMediaUpload(ctx context.Context, msg *bookingv1.StaffInitiateCatalogMediaUploadRequest) (*bookingv1.StaffInitiateCatalogMediaUploadResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffInitiateCatalogMediaUpload(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) StaffConfirmCatalogMediaUpload(ctx context.Context, msg *bookingv1.StaffConfirmCatalogMediaUploadRequest) (*bookingv1.StaffConfirmCatalogMediaUploadResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.StaffConfirmCatalogMediaUpload(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// GetProviderStats batch-reads real rating + completed-booking aggregates from
// booking-service so the admin console shows truth-in-data instead of the
// hard-coded zeros the user-service provider summary carries.
func (c *BookingClient) GetProviderStats(ctx context.Context, msg *bookingv1.GetProviderStatsRequest) (*bookingv1.GetProviderStatsResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.GetProviderStats(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *BookingClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
