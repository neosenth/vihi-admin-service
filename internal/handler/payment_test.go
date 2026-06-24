package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/config"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	bookingv1 "git.xsenth.com/neosenth/vihi-gen-go/booking/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/booking/v1/bookingv1connect"
	commonv1 "git.xsenth.com/neosenth/vihi-gen-go/common/v1"
	paymentv1 "git.xsenth.com/neosenth/vihi-gen-go/payment/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/payment/v1/paymentv1connect"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/user/v1/userv1connect"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

// ---- fake downstream payment service ----

type fakePaymentService struct {
	paymentv1connect.UnimplementedInternalPaymentServiceHandler

	listForReviewCalls   int
	getDetailCalls       int
	listDisputesCalls    int
	resolveDisputeCalls  int
	refundPaymentCalls   int
	refundAmountMinor    int64
	retryPayoutCalls     int
	suspendAccountCalls  int
	lastSuspendUserID    string
	lastResolveDisputeID string
	lastResolveInFavor   bool
	disputeBookingID     string
	disputePaymentID     string
	detailBookingID      string
}

func (s *fakePaymentService) ListPaymentsForReview(_ context.Context, _ *connect.Request[paymentv1.ListPaymentsForReviewRequest]) (*connect.Response[paymentv1.ListPaymentsForReviewResponse], error) {
	s.listForReviewCalls++
	return connect.NewResponse(&paymentv1.ListPaymentsForReviewResponse{
		Payments: []*paymentv1.Payment{{
			Id:      "pay-1",
			PayerId: "payer-1",
			PayeeId: "payee-1",
			Status:  paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_HELD,
		}},
		Pagination: &commonv1.PaginationResponse{TotalItems: 1},
	}), nil
}

func (s *fakePaymentService) GetPaymentDetailForReview(_ context.Context, _ *connect.Request[paymentv1.GetPaymentDetailForReviewRequest]) (*connect.Response[paymentv1.GetPaymentDetailForReviewResponse], error) {
	s.getDetailCalls++
	return connect.NewResponse(&paymentv1.GetPaymentDetailForReviewResponse{
		Payment: &paymentv1.Payment{
			Id:        "pay-1",
			BookingId: s.detailBookingID,
			Status:    paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_HELD,
		},
		Ledger:  []*paymentv1.LedgerEntry{{Id: "led-1"}},
		Payouts: []*paymentv1.Payout{{Id: "po-1"}},
	}), nil
}

func (s *fakePaymentService) ListDisputesForReview(_ context.Context, _ *connect.Request[paymentv1.ListDisputesForReviewRequest]) (*connect.Response[paymentv1.ListDisputesForReviewResponse], error) {
	s.listDisputesCalls++
	return connect.NewResponse(&paymentv1.ListDisputesForReviewResponse{
		Disputes:   []*paymentv1.Dispute{{Id: "dis-1", RaisedBy: "user-1"}},
		Pagination: &commonv1.PaginationResponse{TotalItems: 1},
	}), nil
}

func (s *fakePaymentService) ResolveDispute(_ context.Context, req *connect.Request[paymentv1.ResolveDisputeRequest]) (*connect.Response[paymentv1.ResolveDisputeResponse], error) {
	s.resolveDisputeCalls++
	s.lastResolveDisputeID = req.Msg.GetDisputeId()
	s.lastResolveInFavor = req.Msg.GetResolveInFavorOfClient()
	return connect.NewResponse(&paymentv1.ResolveDisputeResponse{
		Dispute: &paymentv1.Dispute{
			Id:        req.Msg.GetDisputeId(),
			BookingId: s.disputeBookingID,
			PaymentId: s.disputePaymentID,
			Status:    paymentv1.DisputeStatus_DISPUTE_STATUS_RESOLVED_REFUND,
		},
	}), nil
}

func (s *fakePaymentService) RefundPayment(_ context.Context, req *connect.Request[paymentv1.RefundPaymentRequest]) (*connect.Response[paymentv1.RefundPaymentResponse], error) {
	s.refundPaymentCalls++
	s.refundAmountMinor = req.Msg.GetAmountMinor()
	return connect.NewResponse(&paymentv1.RefundPaymentResponse{
		Refund: &paymentv1.Refund{Id: "ref-1"},
	}), nil
}

func (s *fakePaymentService) RetryPayout(_ context.Context, _ *connect.Request[paymentv1.RetryPayoutRequest]) (*connect.Response[paymentv1.RetryPayoutResponse], error) {
	s.retryPayoutCalls++
	return connect.NewResponse(&paymentv1.RetryPayoutResponse{
		Payout: &paymentv1.Payout{Id: "po-1", Status: paymentv1.InternalPaymentStatus_INTERNAL_PAYMENT_STATUS_PAID_OUT},
	}), nil
}

func (s *fakePaymentService) SuspendPayoutAccount(_ context.Context, req *connect.Request[paymentv1.SuspendPayoutAccountRequest]) (*connect.Response[paymentv1.SuspendPayoutAccountResponse], error) {
	s.suspendAccountCalls++
	s.lastSuspendUserID = req.Msg.GetUserId()
	return connect.NewResponse(&paymentv1.SuspendPayoutAccountResponse{
		Account: &paymentv1.ProviderPayoutAccount{
			UserId: req.Msg.GetUserId(),
			Status: paymentv1.PayoutAccountStatus_PAYOUT_ACCOUNT_STATUS_SUSPENDED,
		},
	}), nil
}

// ---- fake downstream booking service (booking/v1 is served by booking-service) ----

type fakeBookingService struct {
	bookingv1connect.UnimplementedInternalBookingServiceHandler

	resolveDisputeCalls  int
	cancelInFlightCalls  int
	lastResolveBookingID string
	lastResolution       bookingv1.DisputeResolution
}

func (s *fakeBookingService) ResolveBookingDispute(_ context.Context, req *connect.Request[bookingv1.ResolveBookingDisputeRequest]) (*connect.Response[bookingv1.ResolveBookingDisputeResponse], error) {
	s.resolveDisputeCalls++
	s.lastResolveBookingID = req.Msg.GetBookingId()
	s.lastResolution = req.Msg.GetResolution()
	return connect.NewResponse(&bookingv1.ResolveBookingDisputeResponse{}), nil
}

func (s *fakeBookingService) CancelInFlightBookingsForStaff(_ context.Context, _ *connect.Request[bookingv1.CancelInFlightBookingsForStaffRequest]) (*connect.Response[bookingv1.CancelInFlightBookingsForStaffResponse], error) {
	s.cancelInFlightCalls++
	return connect.NewResponse(&bookingv1.CancelInFlightBookingsForStaffResponse{CancelledCount: 3}), nil
}

// ---- fake downstream user service (identity resolution) ----

type fakeUserService struct {
	userv1connect.UnimplementedInternalUserServiceHandler
}

func (s *fakeUserService) GetUsersBatch(_ context.Context, req *connect.Request[userv1.GetUsersBatchRequest]) (*connect.Response[userv1.InternalGetUsersBatchResponse], error) {
	users := make([]*userv1.InternalUser, 0, len(req.Msg.GetIds()))
	for _, id := range req.Msg.GetIds() {
		users = append(users, &userv1.InternalUser{Id: id, Username: id})
	}
	return connect.NewResponse(&userv1.InternalGetUsersBatchResponse{Users: users}), nil
}

// ---- harness ----

type paymentTestHarness struct {
	handler  *PaymentHandler
	mock     sqlmock.Sqlmock
	payment  *fakePaymentService
	booking  *fakeBookingService
	staffID  uuid.UUID
	closeFns []func()
}

func (h *paymentTestHarness) close() {
	for i := len(h.closeFns) - 1; i >= 0; i-- {
		h.closeFns[i]()
	}
}

// newPaymentTestHarness wires a PaymentHandler against:
//   - a sqlmock-backed service (auth lookups + audit inserts),
//   - real connect HTTP test servers for the payment + booking internal services.
func newPaymentTestHarness(t *testing.T, refundCapMinor int64) *paymentTestHarness {
	t.Helper()
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	repo := repository.New(sqlx.NewDb(db, "sqlmock"))

	cfg := &config.Config{}
	svc := service.New(cfg, repo, nil, nil)

	pay := &fakePaymentService{detailBookingID: "booking-1", disputeBookingID: "booking-9", disputePaymentID: "pay-1"}
	booking := &fakeBookingService{}
	usr := &fakeUserService{}

	payPath, payHandler := paymentv1connect.NewInternalPaymentServiceHandler(pay)
	paySrv := newH2CTestServer(payPath, payHandler)
	bookingPath, bookingHandler := bookingv1connect.NewInternalBookingServiceHandler(booking)
	bookingSrv := newH2CTestServer(bookingPath, bookingHandler)
	usrPath, usrHandler := userv1connect.NewInternalUserServiceHandler(usr)
	usrSrv := newH2CTestServer(usrPath, usrHandler)

	paymentClient := client.NewPaymentClient(paySrv.URL, "vihi-admin-service-test", paySrv.Client())
	bookingClient := client.NewBookingClient(bookingSrv.URL, "vihi-admin-service-test", bookingSrv.Client())
	userClient := client.NewUserClient(usrSrv.URL, "vihi-admin-service-test", usrSrv.Client())

	h := &paymentTestHarness{
		handler: NewPaymentHandler(svc, paymentClient, bookingClient, userClient, &MediaProxy{}, refundCapMinor),
		mock:    mock,
		payment: pay,
		booking: booking,
		staffID: uuid.New(),
	}
	h.closeFns = append(h.closeFns, paySrv.Close, bookingSrv.Close, usrSrv.Close, func() { _ = db.Close() })
	return h
}

func newH2CTestServer(path string, h http.Handler) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle(path, h)
	srv := httptest.NewUnstartedServer(h2c.NewHandler(mux, &http2.Server{}))
	srv.EnableHTTP2 = true
	srv.Start()
	return srv
}

// expectAuth mocks the session lookup + staff lookup performed by
// AuthenticateRequest, returning an active staff member with the given role.
func (h *paymentTestHarness) expectAuth(role string) {
	sessionCols := []string{"id", "staff_member_id", "expires_at"}
	h.mock.ExpectQuery(`SELECT \* FROM admin_sessions`).
		WillReturnRows(sqlmock.NewRows(sessionCols).AddRow(uuid.New(), h.staffID, time.Now().Add(time.Hour)))
	h.mock.ExpectExec(`UPDATE admin_sessions SET last_seen_at`).WillReturnResult(sqlmock.NewResult(0, 1))

	staffCols := []string{"id", "email", "display_name", "role_key", "status", "password_reset_required"}
	h.mock.ExpectQuery(`SELECT \* FROM admin_staff_members WHERE id = \$1`).
		WithArgs(h.staffID).
		WillReturnRows(sqlmock.NewRows(staffCols).AddRow(h.staffID, "ops@vihi.test", "Ops", role, models.StatusActive, false))
}

// expectAudit mocks a single audit-log insert.
func (h *paymentTestHarness) expectAudit() {
	h.mock.ExpectExec(`INSERT INTO admin_audit_logs`).WillReturnResult(sqlmock.NewResult(1, 1))
}

func reqWithAuth[T any](msg *T) *connect.Request[T] {
	r := connect.NewRequest(msg)
	r.Header().Set("Authorization", "Bearer test-token")
	return r
}

func reqNoAuth[T any](msg *T) *connect.Request[T] {
	return connect.NewRequest(msg)
}

func mustMet(t *testing.T, h *paymentTestHarness) {
	t.Helper()
	if err := h.mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
	}
}

// ---- auth-required tests ----

func TestPayment_AuthRequired(t *testing.T) {
	h := newPaymentTestHarness(t, 5000000)
	defer h.close()

	_, err := h.handler.ListPayments(context.Background(), reqNoAuth(&adminv1.ListPaymentsRequest{}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("ListPayments without auth = %v, want Unauthenticated", connect.CodeOf(err))
	}
	if h.payment.listForReviewCalls != 0 {
		t.Fatalf("downstream should not be called when unauthenticated")
	}
}

// ---- RequireAny gating ----

func TestPayment_SuspendProviderPayoutAccount_RBAC(t *testing.T) {
	// SUPPORT is denied; ADMIN is allowed.
	denied := newPaymentTestHarness(t, 5000000)
	defer denied.close()
	denied.expectAuth(models.RoleSupport)
	_, err := denied.handler.SuspendProviderPayoutAccount(context.Background(), reqWithAuth(&adminv1.SuspendProviderPayoutAccountRequest{
		UserId: "user-1",
		Reason: &adminv1.AdminMutationReason{ReasonCode: "abuse", Reason: "fraud"},
	}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("SUPPORT SuspendProviderPayoutAccount = %v, want PermissionDenied", connect.CodeOf(err))
	}
	if denied.payment.suspendAccountCalls != 0 {
		t.Fatalf("downstream suspend should not run for SUPPORT")
	}
	mustMet(t, denied)

	allowed := newPaymentTestHarness(t, 5000000)
	defer allowed.close()
	allowed.expectAuth(models.RoleAdmin)
	allowed.expectAudit()
	resp, err := allowed.handler.SuspendProviderPayoutAccount(context.Background(), reqWithAuth(&adminv1.SuspendProviderPayoutAccountRequest{
		UserId: "user-7",
		Reason: &adminv1.AdminMutationReason{ReasonCode: "abuse", Reason: "fraud"},
	}))
	if err != nil {
		t.Fatalf("ADMIN SuspendProviderPayoutAccount: %v", err)
	}
	if allowed.payment.suspendAccountCalls != 1 || allowed.payment.lastSuspendUserID != "user-7" {
		t.Fatalf("downstream suspend not invoked correctly: calls=%d userID=%q", allowed.payment.suspendAccountCalls, allowed.payment.lastSuspendUserID)
	}
	if resp.Msg.GetStatus() != paymentv1.PayoutAccountStatus_PAYOUT_ACCOUNT_STATUS_SUSPENDED.String() {
		t.Fatalf("unexpected status %q", resp.Msg.GetStatus())
	}
	mustMet(t, allowed)
}

func TestPayment_CancelInFlightBookings_RBAC(t *testing.T) {
	// ADMIN is denied (owner/super_admin only); OWNER is allowed.
	denied := newPaymentTestHarness(t, 5000000)
	defer denied.close()
	denied.expectAuth(models.RoleAdmin)
	_, err := denied.handler.CancelInFlightBookings(context.Background(), reqWithAuth(&adminv1.CancelInFlightBookingsRequest{
		Reason: &adminv1.AdminMutationReason{ReasonCode: "kill", Reason: "shutdown"},
	}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("ADMIN CancelInFlightBookings = %v, want PermissionDenied", connect.CodeOf(err))
	}
	if denied.booking.cancelInFlightCalls != 0 {
		t.Fatalf("downstream cancel should not run for ADMIN")
	}
	mustMet(t, denied)

	allowed := newPaymentTestHarness(t, 5000000)
	defer allowed.close()
	allowed.expectAuth(models.RoleOwner)
	allowed.expectAudit()
	resp, err := allowed.handler.CancelInFlightBookings(context.Background(), reqWithAuth(&adminv1.CancelInFlightBookingsRequest{
		Reason: &adminv1.AdminMutationReason{ReasonCode: "kill", Reason: "shutdown"},
	}))
	if err != nil {
		t.Fatalf("OWNER CancelInFlightBookings: %v", err)
	}
	if allowed.booking.cancelInFlightCalls != 1 {
		t.Fatalf("downstream cancel not invoked")
	}
	if resp.Msg.GetCancelledCount() != 3 {
		t.Fatalf("cancelled_count = %d, want 3", resp.Msg.GetCancelledCount())
	}
	mustMet(t, allowed)
}

// ---- SUPPORT refund-cap escalation ----

func TestPayment_ForceRefund_SupportCap(t *testing.T) {
	const cap = 5000000

	// Under cap: SUPPORT allowed.
	under := newPaymentTestHarness(t, cap)
	defer under.close()
	under.expectAuth(models.RoleSupport)
	under.expectAudit()
	if _, err := under.handler.ForceRefund(context.Background(), reqWithAuth(&adminv1.ForceRefundRequest{
		PaymentId:   "pay-1",
		AmountMinor: cap - 1,
		Reason:      &adminv1.AdminMutationReason{ReasonCode: "goodwill", Reason: "late pro"},
	})); err != nil {
		t.Fatalf("SUPPORT under-cap refund: %v", err)
	}
	if under.payment.refundPaymentCalls != 1 || under.payment.refundAmountMinor != cap-1 {
		t.Fatalf("under-cap refund not invoked correctly: calls=%d amount=%d", under.payment.refundPaymentCalls, under.payment.refundAmountMinor)
	}
	mustMet(t, under)

	// Over cap: SUPPORT denied, downstream untouched.
	over := newPaymentTestHarness(t, cap)
	defer over.close()
	over.expectAuth(models.RoleSupport)
	_, err := over.handler.ForceRefund(context.Background(), reqWithAuth(&adminv1.ForceRefundRequest{
		PaymentId:   "pay-1",
		AmountMinor: cap + 1,
		Reason:      &adminv1.AdminMutationReason{ReasonCode: "goodwill", Reason: "big refund"},
	}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("SUPPORT over-cap refund = %v, want PermissionDenied", connect.CodeOf(err))
	}
	if over.payment.refundPaymentCalls != 0 {
		t.Fatalf("over-cap refund must not call downstream")
	}
	mustMet(t, over)

	// Full refund (amount 0) by SUPPORT is unbounded -> escalated -> denied.
	full := newPaymentTestHarness(t, cap)
	defer full.close()
	full.expectAuth(models.RoleSupport)
	_, err = full.handler.ForceRefund(context.Background(), reqWithAuth(&adminv1.ForceRefundRequest{
		PaymentId:   "pay-1",
		AmountMinor: 0,
		Reason:      &adminv1.AdminMutationReason{ReasonCode: "goodwill", Reason: "full"},
	}))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("SUPPORT full refund = %v, want PermissionDenied", connect.CodeOf(err))
	}
	if full.payment.refundPaymentCalls != 0 {
		t.Fatalf("full refund by SUPPORT must not call downstream")
	}
	mustMet(t, full)

	// Over cap: ADMIN allowed.
	admin := newPaymentTestHarness(t, cap)
	defer admin.close()
	admin.expectAuth(models.RoleAdmin)
	admin.expectAudit()
	if _, err := admin.handler.ForceRefund(context.Background(), reqWithAuth(&adminv1.ForceRefundRequest{
		PaymentId:   "pay-1",
		AmountMinor: cap + 1,
		Reason:      &adminv1.AdminMutationReason{ReasonCode: "goodwill", Reason: "approved"},
	})); err != nil {
		t.Fatalf("ADMIN over-cap refund: %v", err)
	}
	if admin.payment.refundPaymentCalls != 1 {
		t.Fatalf("ADMIN over-cap refund not invoked")
	}
	mustMet(t, admin)
}

// ---- ResolveDispute: both downstreams + audit ----

func TestPayment_ResolveDispute_CallsBothDownstreamsAndAudits(t *testing.T) {
	h := newPaymentTestHarness(t, 5000000)
	defer h.close()
	h.expectAuth(models.RoleSupport)
	h.expectAudit()

	resp, err := h.handler.ResolveDispute(context.Background(), reqWithAuth(&adminv1.ResolveDisputeRequest{
		DisputeId:     "dis-1",
		ApproveRefund: true,
		Reason:        &adminv1.AdminMutationReason{ReasonCode: "verdict", Reason: "client right"},
	}))
	if err != nil {
		t.Fatalf("ResolveDispute: %v", err)
	}
	if h.payment.resolveDisputeCalls != 1 {
		t.Fatalf("payment ResolveDispute not called")
	}
	if !h.payment.lastResolveInFavor || h.payment.lastResolveDisputeID != "dis-1" {
		t.Fatalf("approve_refund/dispute_id not passed through: favor=%v id=%q", h.payment.lastResolveInFavor, h.payment.lastResolveDisputeID)
	}
	if h.booking.resolveDisputeCalls != 1 || h.booking.lastResolveBookingID != "booking-9" {
		t.Fatalf("booking ResolveBookingDispute not called with booking_id: calls=%d id=%q", h.booking.resolveDisputeCalls, h.booking.lastResolveBookingID)
	}
	if h.booking.lastResolution != bookingv1.DisputeResolution_DISPUTE_RESOLUTION_REFUND_CLIENT {
		t.Fatalf("approve_refund should map to REFUND_CLIENT, got %v", h.booking.lastResolution)
	}
	if resp.Msg.GetDispute().GetDisputeId() != "dis-1" {
		t.Fatalf("unexpected dispute id %q", resp.Msg.GetDispute().GetDisputeId())
	}
	mustMet(t, h)
}

// ---- read RPCs reach downstream ----

func TestPayment_ListAndDetail_Downstream(t *testing.T) {
	list := newPaymentTestHarness(t, 5000000)
	defer list.close()
	list.expectAuth(models.RoleAnalyst)
	lr, err := list.handler.ListPayments(context.Background(), reqWithAuth(&adminv1.ListPaymentsRequest{StatusFilter: "held"}))
	if err != nil {
		t.Fatalf("ListPayments: %v", err)
	}
	if list.payment.listForReviewCalls != 1 || len(lr.Msg.GetPayments()) != 1 {
		t.Fatalf("ListPayments downstream/result wrong: calls=%d n=%d", list.payment.listForReviewCalls, len(lr.Msg.GetPayments()))
	}
	mustMet(t, list)

	detail := newPaymentTestHarness(t, 5000000)
	defer detail.close()
	detail.expectAuth(models.RoleSupport)
	dr, err := detail.handler.GetPaymentDetail(context.Background(), reqWithAuth(&adminv1.GetPaymentDetailRequest{PaymentId: "pay-1"}))
	if err != nil {
		t.Fatalf("GetPaymentDetail: %v", err)
	}
	if detail.payment.getDetailCalls != 1 || dr.Msg.GetPayment().GetPaymentId() != "pay-1" {
		t.Fatalf("GetPaymentDetail wrong: calls=%d", detail.payment.getDetailCalls)
	}
	if len(dr.Msg.GetLedger()) != 1 || len(dr.Msg.GetPayouts()) != 1 {
		t.Fatalf("detail ledger/payouts not mapped")
	}
	mustMet(t, detail)
}
