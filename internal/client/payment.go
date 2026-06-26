package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	paymentv1 "git.xsenth.com/neosenth/vihi-gen-go/payment/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/payment/v1/paymentv1connect"
)

type PaymentClient struct {
	serviceName string
	client      paymentv1connect.InternalPaymentServiceClient
}

func NewPaymentClient(baseURL, serviceName string, httpClient connect.HTTPClient) *PaymentClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &PaymentClient{
		serviceName: serviceName,
		client:      paymentv1connect.NewInternalPaymentServiceClient(httpClient, baseURL),
	}
}

func (c *PaymentClient) ListForReview(ctx context.Context, msg *paymentv1.ListPaymentsForReviewRequest) (*paymentv1.ListPaymentsForReviewResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ListPaymentsForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) GetDetailForReview(ctx context.Context, paymentID string) (*paymentv1.GetPaymentDetailForReviewResponse, error) {
	req := connect.NewRequest(&paymentv1.GetPaymentDetailForReviewRequest{PaymentId: paymentID})
	c.decorate(req)
	resp, err := c.client.GetPaymentDetailForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) ListDisputesForReview(ctx context.Context, msg *paymentv1.ListDisputesForReviewRequest) (*paymentv1.ListDisputesForReviewResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ListDisputesForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) ResolveDispute(ctx context.Context, msg *paymentv1.ResolveDisputeRequest) (*paymentv1.ResolveDisputeResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ResolveDispute(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) RefundPayment(ctx context.Context, msg *paymentv1.RefundPaymentRequest) (*paymentv1.RefundPaymentResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.RefundPayment(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) RetryPayout(ctx context.Context, msg *paymentv1.RetryPayoutRequest) (*paymentv1.RetryPayoutResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.RetryPayout(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) SuspendPayoutAccount(ctx context.Context, msg *paymentv1.SuspendPayoutAccountRequest) (*paymentv1.SuspendPayoutAccountResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.SuspendPayoutAccount(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

// GetPayoutAccountStatuses batch-reads real payout-account onboarding state from
// payment-service so the console reflects each provider's actual payout status
// instead of the user-service summary's payout_ready-only placeholder.
func (c *PaymentClient) GetPayoutAccountStatuses(ctx context.Context, msg *paymentv1.GetPayoutAccountStatusesRequest) (*paymentv1.GetPayoutAccountStatusesResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.GetPayoutAccountStatuses(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *PaymentClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
