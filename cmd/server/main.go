package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/grpcreflect"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/neosenth/vihi-admin-service/internal/client"
	"github.com/neosenth/vihi-admin-service/internal/config"
	"github.com/neosenth/vihi-admin-service/internal/handler"
	"github.com/neosenth/vihi-admin-service/internal/models"
	"github.com/neosenth/vihi-admin-service/internal/repository"
	"github.com/neosenth/vihi-admin-service/internal/service"
	"github.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	db, err := openDB(cfg)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	repo := repository.New(db)
	httpClient := &http.Client{Timeout: 10 * time.Second}
	userClient := client.NewUserClient(cfg.Internal.UserServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	contentClient := client.NewContentClient(cfg.Internal.ContentServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	bookingClient := client.NewBookingClient(cfg.Internal.BookingServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	paymentClient := client.NewPaymentClient(cfg.Internal.PaymentServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	verificationClient := client.NewVerificationClient(cfg.Internal.VerificationServiceURL, cfg.Internal.ServiceName, httpClient)
	interactionClient := client.NewInteractionClient(cfg.Internal.InteractionServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	svc := service.New(cfg, repo, userClient, verificationClient)

	if len(os.Args) > 1 && os.Args[1] == "owner" {
		if err := runOwnerCLI(context.Background(), repo, os.Args[2:]); err != nil {
			log.Fatalf("owner command failed: %v", err)
		}
		return
	}

	mux := http.NewServeMux()
	registerHandlers(mux, svc, repo, userClient, contentClient, bookingClient, paymentClient, verificationClient, interactionClient, cfg)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(err.Error()))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	addr := cfg.Server.Host + ":" + cfg.Server.Port
	srv := &http.Server{
		Addr:              addr,
		Handler:           h2c.NewHandler(mux, &http2.Server{}),
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	go func() {
		log.Printf("starting admin service on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
}

func openDB(cfg *config.Config) (*sqlx.DB, error) {
	db, err := sqlx.Open("postgres", cfg.Database.URL())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	db.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)
	// No startup ping: on scale-to-zero a ping here means every bot that
	// cold-starts the container wakes Postgres before anyone asked for data.
	// The pool dials on first real query. See LAZY_DB_PLAN.md.
	return db, nil
}

func registerHandlers(
	mux *http.ServeMux,
	svc *service.Service,
	repo *repository.Repository,
	userClient *client.UserClient,
	contentClient *client.ContentClient,
	bookingClient *client.BookingClient,
	paymentClient *client.PaymentClient,
	verificationClient *client.VerificationClient,
	interactionClient *client.InteractionClient,
	cfg *config.Config,
) {
	mediaProxy := handler.NewMediaProxy(cfg.Media.CDNDomain, cfg.Media.AuthSecret)
	mux.Handle("/cdn/", mediaProxy)

	// Same-origin upload proxy for curated catalog/banner images: the browser
	// can't PUT cross-origin to the R2 presigned URL (CORS), so it POSTs the
	// cropped image here and admin-service runs the presigned-PUT flow server-side.
	mux.Handle("/catalog-media/upload", handler.NewCatalogUploadHandler(svc, bookingClient))
	mux.Handle("/professional-migrations/", handler.NewProfessionalMigrationHandler(svc, userClient, cfg.Internal))

	sessionPath, sessionHandler := adminv1connect.NewAdminSessionServiceHandler(handler.NewSessionHandler(svc))
	staffPath, staffHandler := adminv1connect.NewAdminStaffServiceHandler(handler.NewStaffHandler(svc, repo))
	userPath, userHandler := adminv1connect.NewAdminUserServiceHandler(handler.NewUserHandler(svc, userClient, contentClient, verificationClient, mediaProxy))
	verificationPath, verificationHandler := adminv1connect.NewAdminVerificationServiceHandler(handler.NewVerificationHandler(svc, verificationClient, userClient, mediaProxy))
	contentPath, contentHandler := adminv1connect.NewAdminContentServiceHandler(handler.NewContentHandler(svc, contentClient, userClient, mediaProxy))
	paymentPath, paymentHandler := adminv1connect.NewAdminPaymentServiceHandler(handler.NewPaymentHandler(svc, paymentClient, bookingClient, userClient, mediaProxy, cfg.Admin.SupportRefundCapMinor))
	catalogPath, catalogHandler := adminv1connect.NewAdminCatalogServiceHandler(handler.NewCatalogHandler(svc, bookingClient, userClient, paymentClient, verificationClient, mediaProxy))
	metricsPath, metricsHandler := adminv1connect.NewAdminMetricsServiceHandler(handler.NewMetricsHandler(svc, userClient, contentClient, verificationClient, interactionClient))
	appPath, appHandler := adminv1connect.NewAdminAppUpdateServiceHandler(handler.NewAppHandler(svc, userClient))

	mux.Handle(sessionPath, sessionHandler)
	mux.Handle(staffPath, staffHandler)
	mux.Handle(userPath, userHandler)
	mux.Handle(verificationPath, verificationHandler)
	mux.Handle(contentPath, contentHandler)
	mux.Handle(paymentPath, paymentHandler)
	mux.Handle(catalogPath, catalogHandler)
	mux.Handle(metricsPath, metricsHandler)
	mux.Handle(appPath, appHandler)

	if cfg.Service.EnableReflection {
		reflector := grpcreflect.NewStaticReflector(
			adminv1connect.AdminSessionServiceName,
			adminv1connect.AdminStaffServiceName,
			adminv1connect.AdminUserServiceName,
			adminv1connect.AdminVerificationServiceName,
			adminv1connect.AdminContentServiceName,
			adminv1connect.AdminPaymentServiceName,
			adminv1connect.AdminCatalogServiceName,
			adminv1connect.AdminMetricsServiceName,
			adminv1connect.AdminAppUpdateServiceName,
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
	}
}

func runOwnerCLI(ctx context.Context, repo *repository.Repository, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: owner create --email EMAIL --display-name NAME [--password-stdin] | owner reset-password --email EMAIL [--password-stdin] | owner revoke --email EMAIL")
	}
	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("owner create", flag.ContinueOnError)
		email := fs.String("email", "", "owner email")
		displayName := fs.String("display-name", "", "owner display name")
		passwordStdin := fs.Bool("password-stdin", false, "read password from stdin")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return createOwner(ctx, repo, *email, *displayName, *passwordStdin)
	case "reset-password":
		fs := flag.NewFlagSet("owner reset-password", flag.ContinueOnError)
		email := fs.String("email", "", "owner email")
		passwordStdin := fs.Bool("password-stdin", false, "read password from stdin")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return resetOwnerPassword(ctx, repo, *email, *passwordStdin)
	case "revoke":
		fs := flag.NewFlagSet("owner revoke", flag.ContinueOnError)
		email := fs.String("email", "", "owner email")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return revokeOwner(ctx, repo, *email)
	default:
		return fmt.Errorf("unknown owner subcommand %q", args[0])
	}
}

func createOwner(ctx context.Context, repo *repository.Repository, rawEmail, displayName string, passwordStdin bool) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if err := validateOwnerEmail(email); err != nil {
		return err
	}
	password, generated, err := passwordForOwnerCLI(passwordStdin)
	if err != nil {
		return err
	}
	passwordHash, err := service.HashPassword(password)
	if err != nil {
		return err
	}
	staff, err := repo.CreateStaff(ctx, &models.StaffMember{
		Email:                 email,
		DisplayName:           strings.TrimSpace(displayName),
		RoleKey:               models.RoleOwner,
		Status:                models.StatusActive,
		MFARequired:           true,
		PasswordHash:          passwordHash,
		PasswordResetRequired: generated,
	})
	if err != nil {
		return err
	}
	if err := recordOwnerCLIAudit(ctx, repo, staff, "owner.create_cli", "owner account created from admin-service CLI", nil, service.StaffAuditSnapshot(staff)); err != nil {
		return err
	}
	if generated {
		fmt.Printf("owner created: staff_id=%s email=%s temporary_password=%s\n", staff.ID, staff.Email, password)
	} else {
		fmt.Printf("owner created: staff_id=%s email=%s\n", staff.ID, staff.Email)
	}
	return nil
}

func resetOwnerPassword(ctx context.Context, repo *repository.Repository, rawEmail string, passwordStdin bool) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if err := validateOwnerEmail(email); err != nil {
		return err
	}
	staff, err := repo.GetStaffByEmail(ctx, email)
	if err != nil {
		return err
	}
	if staff == nil || staff.RoleKey != models.RoleOwner || staff.Status == models.StatusRevoked {
		return repository.NotFound("owner")
	}
	password, generated, err := passwordForOwnerCLI(passwordStdin)
	if err != nil {
		return err
	}
	passwordHash, err := service.HashPassword(password)
	if err != nil {
		return err
	}
	updated, err := repo.UpdateStaffPassword(ctx, staff.ID, passwordHash, generated)
	if err != nil {
		return err
	}
	if updated == nil {
		return repository.NotFound("owner")
	}
	if err := repo.RevokeStaffSessions(ctx, staff.ID, staff.ID); err != nil {
		return err
	}
	if err := recordOwnerCLIAudit(ctx, repo, updated, "owner.reset_password_cli", "owner password reset from admin-service CLI", service.StaffAuditSnapshot(staff), service.StaffAuditSnapshot(updated)); err != nil {
		return err
	}
	if generated {
		fmt.Printf("owner password reset: staff_id=%s email=%s temporary_password=%s\n", updated.ID, updated.Email, password)
	} else {
		fmt.Printf("owner password reset: staff_id=%s email=%s\n", updated.ID, updated.Email)
	}
	return nil
}

func revokeOwner(ctx context.Context, repo *repository.Repository, rawEmail string) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if err := validateOwnerEmail(email); err != nil {
		return err
	}
	staff, err := repo.GetStaffByEmail(ctx, email)
	if err != nil {
		return err
	}
	if staff == nil || staff.RoleKey != models.RoleOwner {
		return repository.NotFound("owner")
	}
	activeOwners, err := repo.CountActiveOwners(ctx)
	if err != nil {
		return err
	}
	if staff.Status == models.StatusActive && activeOwners <= 1 {
		return fmt.Errorf("cannot revoke the last active owner")
	}
	updated, err := repo.UpdateStaffStatus(ctx, staff.ID, models.StatusRevoked, staff.ID)
	if err != nil {
		return err
	}
	if err := repo.RevokeStaffSessions(ctx, staff.ID, staff.ID); err != nil {
		return err
	}
	if err := recordOwnerCLIAudit(ctx, repo, staff, "owner.revoke_cli", "owner account revoked from admin-service CLI", service.StaffAuditSnapshot(staff), service.StaffAuditSnapshot(updated)); err != nil {
		return err
	}
	fmt.Printf("owner revoked: staff_id=%s email=%s\n", staff.ID, staff.Email)
	return nil
}

func validateOwnerEmail(email string) error {
	if email == "" {
		return fmt.Errorf("email is required")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return fmt.Errorf("invalid email: %w", err)
	}
	return nil
}

func passwordForOwnerCLI(passwordStdin bool) (string, bool, error) {
	if !passwordStdin {
		password, err := service.GenerateTemporaryPassword()
		return password, true, err
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", false, err
	}
	password := strings.TrimRight(string(raw), "\r\n")
	if password == "" {
		return "", false, fmt.Errorf("password stdin was empty")
	}
	return password, false, nil
}

func recordOwnerCLIAudit(ctx context.Context, repo *repository.Repository, staff *models.StaffMember, action, reason string, before, after any) error {
	if staff == nil {
		return nil
	}
	return repo.CreateAuditLog(ctx, &models.AuditLog{
		ActorUserID:  uuid.NullUUID{},
		ActorStaffID: repository.NewNullUUID(staff.ID),
		ActorRoleKey: models.RoleOwner,
		Action:       action,
		TargetType:   "staff_member",
		TargetID:     staff.ID.String(),
		ReasonCode:   "owner_cli",
		Reason:       reason,
		BeforeJSON:   repository.JSON(before),
		AfterJSON:    repository.JSON(after),
		Metadata: repository.JSON(map[string]any{
			"target_email": staff.Email,
			"cli_managed":  true,
		}),
	})
}
