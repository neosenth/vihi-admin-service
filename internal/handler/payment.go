package handler

import (
	"context"
	"strings"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
	paymentv1 "git.xsenth.com/neosenth/vihi-gen-go/payment/v1"
)

type PaymentHandler struct {
	service        *service.Service
	client         *client.PaymentClient
	bookingClient  *client.BookingClient
	userClient     *client.UserClient
	media          *MediaProxy
	refundCapMinor int64
}

func NewPaymentHandler(svc *service.Service, paymentClient *client.PaymentClient, bookingClient *client.BookingClient, userClient *client.UserClient, media *MediaProxy, supportRefundCapMinor int64) *PaymentHandler {
	return &PaymentHandler{
		service:        svc,
		client:         paymentClient,
		bookingClient:  bookingClient,
		userClient:     userClient,
		media:          media,
		refundCapMinor: supportRefundCapMinor,
	}
}

var _ adminv1connect.AdminPaymentServiceHandler = (*PaymentHandler)(nil)

func (h *PaymentHandler) ListPayments(ctx context.Context, req *connect.Request[adminv1.ListPaymentsRequest]) (*connect.Response[adminv1.ListPaymentsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.client.ListForReview(ctx, &paymentv1.ListPaymentsForReviewRequest{
		Query:        req.Msg.GetQuery(),
		StatusFilter: adminPaymentStatusFilter(req.Msg.GetStatusFilter()),
		Pagination:   req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	out := make([]*adminv1.AdminPayment, 0, len(resp.GetPayments()))
	ids := make([]string, 0, len(resp.GetPayments())*2)
	for _, p := range resp.GetPayments() {
		admin := paymentToAdmin(p)
		out = append(out, admin)
		ids = append(ids, admin.GetPayerId(), admin.GetPayeeId())
	}
	return connect.NewResponse(&adminv1.ListPaymentsResponse{
		Payments:   out,
		Pagination: resp.GetPagination(),
		Users:      resolveUserIdentities(ctx, h.userClient, h.media, ids),
	}), nil
}

func (h *PaymentHandler) GetPaymentDetail(ctx context.Context, req *connect.Request[adminv1.GetPaymentDetailRequest]) (*connect.Response[adminv1.GetPaymentDetailResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	detail, err := h.client.GetDetailForReview(ctx, req.Msg.GetPaymentId())
	if err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.GetPaymentDetailResponse{
		Payment: paymentToAdmin(detail.GetPayment()),
		Ledger:  ledgerToAdmin(detail.GetLedger()),
		Payouts: payoutsToAdmin(detail.GetPayouts()),
	}), nil
}

func (h *PaymentHandler) ListDisputes(ctx context.Context, req *connect.Request[adminv1.ListDisputesRequest]) (*connect.Response[adminv1.ListDisputesResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport, models.RoleAnalyst); err != nil {
		return nil, toConnectError(err)
	}
	resp, err := h.client.ListDisputesForReview(ctx, &paymentv1.ListDisputesForReviewRequest{
		StatusFilter: adminDisputeStatusFilter(req.Msg.GetStatusFilter()),
		Pagination:   req.Msg.GetPagination(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	out := make([]*adminv1.AdminDispute, 0, len(resp.GetDisputes()))
	ids := make([]string, 0, len(resp.GetDisputes()))
	for _, d := range resp.GetDisputes() {
		admin := disputeToAdmin(d)
		out = append(out, admin)
		ids = append(ids, admin.GetRaisedBy())
	}
	return connect.NewResponse(&adminv1.ListDisputesResponse{
		Disputes:   out,
		Pagination: resp.GetPagination(),
		Users:      resolveUserIdentities(ctx, h.userClient, h.media, ids),
	}), nil
}

// ResolveDispute resolves both the booking workflow and the money side. Because
// the admin request only carries dispute_id, the payment side is resolved first
// (it returns the dispute, which carries the booking_id), then the booking
// workflow is advanced via the staff RPC. approve_refund maps to REFUND_CLIENT,
// otherwise RELEASE_PRO.
func (h *PaymentHandler) ResolveDispute(ctx context.Context, req *connect.Request[adminv1.ResolveDisputeRequest]) (*connect.Response[adminv1.ResolveDisputeResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	approveRefund := req.Msg.GetApproveRefund()

	payResp, err := h.client.ResolveDispute(ctx, &paymentv1.ResolveDisputeRequest{
		IdempotencyKey:         requestID,
		DisputeId:              req.Msg.GetDisputeId(),
		ResolveInFavorOfClient: approveRefund,
		ResolvedBy:             auth.Staff.ID.String(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	dispute := payResp.GetDispute()

	if bookingID := strings.TrimSpace(dispute.GetBookingId()); bookingID != "" {
		resolution := bookingv1.DisputeResolution_DISPUTE_RESOLUTION_RELEASE_PRO
		if approveRefund {
			resolution = bookingv1.DisputeResolution_DISPUTE_RESOLUTION_REFUND_CLIENT
		}
		if _, err := h.bookingClient.ResolveDispute(ctx, &bookingv1.ResolveBookingDisputeRequest{
			BookingId:  bookingID,
			Resolution: resolution,
			Note:       reason,
		}); err != nil {
			return nil, toConnectError(err)
		}
	}

	adminDispute := disputeToAdmin(dispute)
	var adminPayment *adminv1.AdminPayment
	if paymentID := strings.TrimSpace(dispute.GetPaymentId()); paymentID != "" {
		if detail, derr := h.client.GetDetailForReview(ctx, paymentID); derr == nil {
			adminPayment = paymentToAdmin(detail.GetPayment())
		}
	}

	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "payment.resolve_dispute",
		TargetType: "dispute",
		TargetID:   req.Msg.GetDisputeId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"status":         adminDispute.GetStatus(),
			"approve_refund": approveRefund,
		},
		Metadata: map[string]any{
			"payment_id": dispute.GetPaymentId(),
			"booking_id": dispute.GetBookingId(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ResolveDisputeResponse{
		Dispute: adminDispute,
		Payment: adminPayment,
	}), nil
}

// ForceRefund issues a refund against a payment. SUPPORT may refund up to the
// configured per-refund cap; refunds above the cap (and full refunds, whose
// amount is unbounded) require an Admin-or-higher role.
func (h *PaymentHandler) ForceRefund(ctx context.Context, req *connect.Request[adminv1.ForceRefundRequest]) (*connect.Response[adminv1.ForceRefundResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	amountMinor := req.Msg.GetAmountMinor()
	// SUPPORT is capped per-refund. A full refund (amount 0) or any amount above
	// the cap must be escalated to Admin+.
	if auth.Staff.RoleKey == models.RoleSupport && (amountMinor <= 0 || amountMinor > h.refundCapMinor) {
		if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
			return nil, toConnectError(err)
		}
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())

	// RefundPayment keys on booking_id; resolve it from the payment detail.
	detail, err := h.client.GetDetailForReview(ctx, req.Msg.GetPaymentId())
	if err != nil {
		return nil, toConnectError(err)
	}
	bookingID := strings.TrimSpace(detail.GetPayment().GetBookingId())
	if bookingID == "" {
		return nil, connectErrorInvalid("payment has no associated booking to refund")
	}
	if _, err := h.client.RefundPayment(ctx, &paymentv1.RefundPaymentRequest{
		IdempotencyKey: requestID,
		BookingId:      bookingID,
		AmountMinor:    amountMinor,
		Reason:         reason,
	}); err != nil {
		return nil, toConnectError(err)
	}

	updated := paymentToAdmin(detail.GetPayment())
	if refreshed, rerr := h.client.GetDetailForReview(ctx, req.Msg.GetPaymentId()); rerr == nil {
		updated = paymentToAdmin(refreshed.GetPayment())
	}

	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "payment.force_refund",
		TargetType: "payment",
		TargetID:   req.Msg.GetPaymentId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"status": updated.GetStatus(),
		},
		Metadata: map[string]any{
			"booking_id":   bookingID,
			"amount_minor": amountMinor,
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.ForceRefundResponse{Payment: updated}), nil
}

func (h *PaymentHandler) RetryPayout(ctx context.Context, req *connect.Request[adminv1.RetryPayoutRequest]) (*connect.Response[adminv1.RetryPayoutResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin, models.RoleSupport); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.RetryPayout(ctx, &paymentv1.RetryPayoutRequest{
		IdempotencyKey: requestID,
		PayoutId:       req.Msg.GetPayoutId(),
		ResolvedBy:     auth.Staff.ID.String(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	payout := payoutToAdmin(resp.GetPayout())
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "payment.retry_payout",
		TargetType: "payout",
		TargetID:   req.Msg.GetPayoutId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"status": payout.GetStatus(),
		},
		Metadata: map[string]any{
			"payment_id": payout.GetPaymentId(),
			"payee_id":   payout.GetPayeeId(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.RetryPayoutResponse{Payout: payout}), nil
}

func (h *PaymentHandler) SuspendProviderPayoutAccount(ctx context.Context, req *connect.Request[adminv1.SuspendProviderPayoutAccountRequest]) (*connect.Response[adminv1.SuspendProviderPayoutAccountResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin, models.RoleAdmin); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.client.SuspendPayoutAccount(ctx, &paymentv1.SuspendPayoutAccountRequest{
		UserId:     req.Msg.GetUserId(),
		ResolvedBy: auth.Staff.ID.String(),
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	status := resp.GetAccount().GetStatus().String()
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "payment.suspend_payout_account",
		TargetType: "payout_account",
		TargetID:   req.Msg.GetUserId(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"status": status,
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.SuspendProviderPayoutAccountResponse{
		UserId: req.Msg.GetUserId(),
		Status: status,
	}), nil
}

func (h *PaymentHandler) CancelInFlightBookings(ctx context.Context, req *connect.Request[adminv1.CancelInFlightBookingsRequest]) (*connect.Response[adminv1.CancelInFlightBookingsResponse], error) {
	auth, err := h.service.AuthenticateRequest(ctx, req.Header())
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RequireAny(auth.Staff, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, toConnectError(err)
	}
	reasonCode, reason, requestID := mutationParts(req.Msg.GetReason())
	resp, err := h.bookingClient.CancelInFlightForStaff(ctx, &bookingv1.CancelInFlightBookingsForStaffRequest{
		Reason: reason,
	})
	if err != nil {
		return nil, toConnectError(err)
	}
	if err := h.service.RecordAudit(ctx, auth, req.Header(), service.AuditRecord{
		RequestID:  requestID,
		Action:     "payment.cancel_in_flight_bookings",
		TargetType: "booking",
		TargetID:   "*",
		ReasonCode: reasonCode,
		Reason:     reason,
		After: map[string]any{
			"cancelled_count": resp.GetCancelledCount(),
		},
	}); err != nil {
		return nil, toConnectError(err)
	}
	return connect.NewResponse(&adminv1.CancelInFlightBookingsResponse{
		CancelledCount: int64(resp.GetCancelledCount()),
	}), nil
}

func paymentToAdmin(p *paymentv1.Payment) *adminv1.AdminPayment {
	if p == nil {
		return nil
	}
	return &adminv1.AdminPayment{
		PaymentId:        p.GetId(),
		BookingId:        p.GetBookingId(),
		ServiceId:        p.GetServiceId(),
		PayerId:          p.GetPayerId(),
		PayeeId:          p.GetPayeeId(),
		AmountMinor:      p.GetAmountMinor(),
		Currency:         p.GetCurrency(),
		Type:             p.GetType().String(),
		Status:           p.GetStatus().String(),
		Provider:         p.GetProvider(),
		PlatformFeeMinor: p.GetPlatformFeeMinor(),
		CreatedAt:        p.GetCreatedAt(),
		UpdatedAt:        p.GetUpdatedAt(),
	}
}

func ledgerToAdmin(entries []*paymentv1.LedgerEntry) []*adminv1.AdminLedgerEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]*adminv1.AdminLedgerEntry, 0, len(entries))
	for _, e := range entries {
		if e == nil {
			continue
		}
		out = append(out, &adminv1.AdminLedgerEntry{
			Id:          e.GetId(),
			TxnGroup:    e.GetTxnGroup(),
			PaymentId:   e.GetPaymentId(),
			Account:     e.GetAccount(),
			Direction:   e.GetDirection(),
			AmountMinor: e.GetAmountMinor(),
			Currency:    e.GetCurrency(),
			EntryType:   e.GetEntryType(),
			CreatedAt:   e.GetCreatedAt(),
		})
	}
	return out
}

func payoutsToAdmin(payouts []*paymentv1.Payout) []*adminv1.AdminPayout {
	if len(payouts) == 0 {
		return nil
	}
	out := make([]*adminv1.AdminPayout, 0, len(payouts))
	for _, p := range payouts {
		out = append(out, payoutToAdmin(p))
	}
	return out
}

func payoutToAdmin(p *paymentv1.Payout) *adminv1.AdminPayout {
	if p == nil {
		return nil
	}
	return &adminv1.AdminPayout{
		PayoutId:         p.GetId(),
		PaymentId:        p.GetPaymentId(),
		PayeeId:          p.GetPayeeId(),
		GrossMinor:       p.GetGrossMinor(),
		PlatformFeeMinor: p.GetPlatformFeeMinor(),
		NetMinor:         p.GetNetMinor(),
		Currency:         p.GetCurrency(),
		Status:           p.GetStatus().String(),
		CreatedAt:        p.GetCreatedAt(),
		PaidOutAt:        p.GetPaidOutAt(),
	}
}

func disputeToAdmin(d *paymentv1.Dispute) *adminv1.AdminDispute {
	if d == nil {
		return nil
	}
	return &adminv1.AdminDispute{
		DisputeId:    d.GetId(),
		PaymentId:    d.GetPaymentId(),
		ServiceId:    d.GetServiceId(),
		BookingId:    d.GetBookingId(),
		RaisedBy:     d.GetRaisedBy(),
		Status:       d.GetStatus().String(),
		Reason:       d.GetReason(),
		EvidenceUrls: d.GetEvidenceUrls(),
		ResolvedBy:   d.GetResolvedBy(),
		CreatedAt:    d.GetCreatedAt(),
		ResolvedAt:   d.GetResolvedAt(),
	}
}

// adminPaymentStatusFilter maps the admin flat status string (either the bare
// enum suffix like "held" or the full proto name) to the payment.v1 enum.
// Unknown/empty values map to UNSPECIFIED (no filter).
func adminPaymentStatusFilter(value string) paymentv1.InternalPaymentStatus {
	key := normalizeStatusKey(value)
	switch key {
	case "CREATED":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_CREATED
	case "AUTHORIZED":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_AUTHORIZED
	case "HELD":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_HELD
	case "RELEASED":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_RELEASED
	case "PAID_OUT", "PAIDOUT":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_PAID_OUT
	case "REFUNDED":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_REFUNDED
	case "FAILED":
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_FAILED
	default:
		return paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_UNSPECIFIED
	}
}

func adminDisputeStatusFilter(value string) paymentv1.DisputeStatus {
	key := normalizeStatusKey(value)
	switch key {
	case "OPEN":
		return paymentv1.DisputeStatus_DISPUTE_STATUS_OPEN
	case "RESOLVED_REFUND", "RESOLVEDREFUND":
		return paymentv1.DisputeStatus_DISPUTE_STATUS_RESOLVED_REFUND
	case "RESOLVED_RELEASE", "RESOLVEDRELEASE":
		return paymentv1.DisputeStatus_DISPUTE_STATUS_RESOLVED_RELEASE
	case "CLOSED":
		return paymentv1.DisputeStatus_DISPUTE_STATUS_CLOSED
	default:
		return paymentv1.DisputeStatus_DISPUTE_STATUS_UNSPECIFIED
	}
}

// normalizeStatusKey upper-cases the value and strips the proto enum prefix so
// both "held" and "INTERNAL_PAYMENT_STATUS_HELD" resolve to "HELD".
func normalizeStatusKey(value string) string {
	v := strings.ToUpper(strings.TrimSpace(value))
	for _, prefix := range []string{"INTERNAL_PAYMENT_STATUS_", "DISPUTE_STATUS_"} {
		v = strings.TrimPrefix(v, prefix)
	}
	return v
}
