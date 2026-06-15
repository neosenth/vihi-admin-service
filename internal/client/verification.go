package client

import (
	"context"
	"net/http"

	"connectrpc.com/connect"
	verificationv1 "git.xsenth.com/neosenth/vihi-gen-go/verification/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/verification/v1/verificationv1connect"
)

type VerificationClient struct {
	serviceName string
	client      verificationv1connect.InternalVerificationServiceClient
}

func NewVerificationClient(baseURL, serviceName string, httpClient connect.HTTPClient) *VerificationClient {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &VerificationClient{
		serviceName: serviceName,
		client:      verificationv1connect.NewInternalVerificationServiceClient(httpClient, baseURL),
	}
}

func (c *VerificationClient) GetSummary(ctx context.Context, userID string) (*verificationv1.UserVerificationSummary, error) {
	req := connect.NewRequest(&verificationv1.GetUserVerificationSummaryRequest{UserId: userID})
	c.decorate(req)
	resp, err := c.client.GetUserVerificationSummary(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetSummary(), nil
}

func (c *VerificationClient) ListAttempts(ctx context.Context, msg *verificationv1.ListVerificationAttemptsForReviewRequest) (*verificationv1.ListVerificationAttemptsForReviewResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ListVerificationAttemptsForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *VerificationClient) GetAttempt(ctx context.Context, attemptID string) (*verificationv1.GetVerificationAttemptForReviewResponse, error) {
	req := connect.NewRequest(&verificationv1.GetVerificationAttemptForReviewRequest{AttemptId: attemptID})
	c.decorate(req)
	resp, err := c.client.GetVerificationAttemptForReview(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *VerificationClient) ApplyManualReviewDecision(ctx context.Context, msg *verificationv1.ApplyManualReviewDecisionRequest) (*verificationv1.ApplyManualReviewDecisionResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.ApplyManualReviewDecision(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *VerificationClient) RevokeUserVerification(ctx context.Context, msg *verificationv1.RevokeUserVerificationRequest) (*verificationv1.RevokeUserVerificationResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.RevokeUserVerification(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *VerificationClient) RevokeAllUserVerifications(ctx context.Context, msg *verificationv1.RevokeAllUserVerificationsRequest) (*verificationv1.RevokeAllUserVerificationsResponse, error) {
	req := connect.NewRequest(msg)
	c.decorate(req)
	resp, err := c.client.RevokeAllUserVerifications(ctx, req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func (c *VerificationClient) decorate(req connect.AnyRequest) {
	req.Header().Set("X-Service-Name", c.serviceName)
}
