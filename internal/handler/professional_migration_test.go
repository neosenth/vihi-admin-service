package handler

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/neosenth/vihi-admin-service/internal/client"
	"github.com/neosenth/vihi-admin-service/internal/config"
	"github.com/neosenth/vihi-admin-service/internal/models"
	"github.com/neosenth/vihi-admin-service/internal/service"
)

type migrationTestAuth struct {
	denied, roleDenied, auditDenied bool
	audits                          int
	staffID                         uuid.UUID
}

func (a *migrationTestAuth) AuthenticateRequest(context.Context, http.Header) (*service.AuthenticatedSession, error) {
	if a.denied {
		return nil, errors.New("denied")
	}
	return &service.AuthenticatedSession{Staff: &models.StaffMember{ID: a.staffID}}, nil
}
func (a *migrationTestAuth) RequireAny(*models.StaffMember, ...string) error {
	if a.roleDenied {
		return errors.New("denied")
	}
	return nil
}
func (a *migrationTestAuth) RecordAudit(context.Context, *service.AuthenticatedSession, http.Header, service.AuditRecord) error {
	a.audits++
	if a.auditDenied {
		return errors.New("audit down")
	}
	return nil
}

type migrationTestAccounts struct {
	calls   int
	claimed bool
	actor   string
}

func (a *migrationTestAccounts) PrepareProfessionalImport(_ context.Context, in *client.PrepareProfessionalImportRequest) (*client.PrepareProfessionalImportResponse, error) {
	a.calls++
	a.actor = in.StaffID
	return &client.PrepareProfessionalImportResponse{UserID: "reserved-user"}, nil
}
func (a *migrationTestAccounts) GetProfessionalImport(context.Context, string) (string, error) {
	a.calls++
	if a.claimed {
		return "", &client.ProfessionalImportError{Status: 404}
	}
	return "reserved-user", nil
}
func (a *migrationTestAccounts) LookupProfessionalImport(context.Context, string, string) (*client.ProfessionalImportAccount, error) {
	return &client.ProfessionalImportAccount{UserID: "reserved-user", ClaimPhone: "+000123456789"}, nil
}
func (a *migrationTestAccounts) SetProfessionalImportClaimPhone(_ context.Context, in *client.SetImportClaimPhoneRequest) (*client.ProfessionalImportAccount, error) {
	a.calls++
	a.actor = in.StaffID
	return &client.ProfessionalImportAccount{UserID: in.UserID, ClaimPhone: in.ClaimPhone}, nil
}

type migrationRoundTrip func(*http.Request) (*http.Response, error)

func (f migrationRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestMigrationBoundaryFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name                       string
		auth, role, audit, claimed bool
		procedure                  string
		want                       int
	}{{"unauthenticated", true, false, false, false, "/user.v1.UserService/BecomeProvider", 401}, {"wrong role", false, true, false, false, "/user.v1.UserService/BecomeProvider", 403}, {"credentials API", false, false, false, false, "/user.v1.UserService/InitiatePasswordChange", 400}, {"audit down", false, false, true, false, "/user.v1.UserService/BecomeProvider", 503}, {"claimed account", false, false, false, true, "/user.v1.UserService/BecomeProvider", 404}} {
		t.Run(test.name, func(t *testing.T) {
			auth := &migrationTestAuth{denied: test.auth, roleDenied: test.role, auditDenied: test.audit, staffID: uuid.New()}
			accounts := &migrationTestAccounts{claimed: test.claimed}
			downstream := 0
			h := &ProfessionalMigrationHandler{service: auth, accounts: accounts, internal: config.InternalConfig{UserServiceBaseURL: "http://localhost:8001"}, http: &http.Client{Transport: migrationRoundTrip(func(r *http.Request) (*http.Response, error) { downstream++; return nil, errors.New("unexpected call") })}}
			req := httptest.NewRequest("POST", "/professional-migrations/rpc", strings.NewReader(`{"instagramHandle":"professional","requestId":"request-1","procedure":"`+test.procedure+`","payload":{}}`))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != test.want || downstream != 0 {
				t.Fatalf("status=%d downstream=%d; want %d and no downstream calls", w.Code, downstream, test.want)
			}
		})
	}
}

func TestMigrationProxyUsesReservedIdentityAndDoesNotForwardCredentials(t *testing.T) {
	auth := &migrationTestAuth{staffID: uuid.New()}
	accounts := &migrationTestAccounts{}
	h := &ProfessionalMigrationHandler{service: auth, accounts: accounts, internal: config.InternalConfig{UserServiceBaseURL: "http://localhost:8001"}, http: &http.Client{Transport: migrationRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-User-ID") != "reserved-user" || r.Header.Get("X-User-Role") != "user" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("untrusted identity or credentials forwarded")
		}
		if auth.audits != 1 {
			t.Fatal("mutation happened without prior audit")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"providerProfile":{}}`))}, nil
	})}}
	req := httptest.NewRequest("POST", "/professional-migrations/rpc", strings.NewReader(`{"instagramHandle":"professional","requestId":"request-1","procedure":"/user.v1.UserService/BecomeProvider","payload":{}}`))
	req.Header.Set("X-User-ID", "victim")
	req.Header.Set("X-User-Role", "super_admin")
	req.Header.Set("Authorization", "Bearer staff-token")
	req.Header.Set("Cookie", "secret-cookie")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

func TestMigrationPrepareUsesAuthenticatedActor(t *testing.T) {
	auth := &migrationTestAuth{staffID: uuid.New()}
	accounts := &migrationTestAccounts{}
	h := &ProfessionalMigrationHandler{service: auth, accounts: accounts}
	req := httptest.NewRequest("POST", "/professional-migrations/prepare", strings.NewReader(`{"instagramHandle":"professional","staffId":"forged"}`))
	req.Header.Set("X-Request-ID", "request-1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || accounts.actor != auth.staffID.String() {
		t.Fatalf("status %d actor %s", w.Code, accounts.actor)
	}
}

func TestMigrationClaimPhoneRequiresAuditAndUsesStaffActor(t *testing.T) {
	for _, denied := range []bool{false, true} {
		auth := &migrationTestAuth{staffID: uuid.New(), auditDenied: denied}
		accounts := &migrationTestAccounts{}
		h := &ProfessionalMigrationHandler{service: auth, accounts: accounts}
		req := httptest.NewRequest("POST", "/professional-migrations/claim-phone", strings.NewReader(`{"userId":"target","expectedClaimPhone":"+000123456789","claimPhone":"+919980118729","reason":"Artist supplied real phone","requestId":"change-1"}`))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if denied {
			if w.Code != 503 || accounts.calls != 0 {
				t.Fatal("claim reservation changed without audit")
			}
		} else {
			if w.Code != 200 || accounts.actor != auth.staffID.String() || accounts.calls != 1 {
				t.Fatal("claim update did not use the authenticated staff actor")
			}
		}
	}
}

func TestMigrationThumbnailOperationsUseAuditedReservedIdentity(t *testing.T) {
	for _, operation := range []string{"InitiateThumbnailUpload", "ConfirmThumbnailUpload"} {
		t.Run(operation, func(t *testing.T) {
			auth := &migrationTestAuth{staffID: uuid.New()}
			accounts := &migrationTestAccounts{}
			procedure := "/video.v1.VideoService/" + operation
			h := &ProfessionalMigrationHandler{service: auth, accounts: accounts, internal: config.InternalConfig{VideoServiceBaseURL: "http://localhost:8002"}, http: &http.Client{Transport: migrationRoundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != "http://localhost:8002"+procedure || r.Header.Get("X-User-ID") != "reserved-user" || r.Header.Get("Authorization") != "" || auth.audits != 1 {
					t.Fatal("thumbnail operation escaped its audited identity boundary")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}}
			req := httptest.NewRequest("POST", "/professional-migrations/rpc", strings.NewReader(`{"instagramHandle":"professional","requestId":"cover-1","procedure":"`+procedure+`","payload":{"videoId":"video-1"}}`))
			req.Header.Set("Authorization", "Bearer staff-token")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Fatalf("thumbnail request returned %d", w.Code)
			}
		})
	}
}
