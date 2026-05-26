package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/grpcreflect"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/config"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/handler"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	"git.xsenth.com/neosenth/vihi-gen-go/admin/v1/adminv1connect"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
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
	gigClient := client.NewGigClient(cfg.Internal.GigServiceBaseURL, cfg.Internal.ServiceName, httpClient)
	verificationClient := client.NewVerificationClient(cfg.Internal.VerificationServiceURL, cfg.Internal.ServiceName, httpClient)
	svc := service.New(cfg, repo, userClient, verificationClient)

	if len(os.Args) > 1 && os.Args[1] == "owner" {
		if err := runOwnerCLI(context.Background(), repo, userClient, os.Args[2:]); err != nil {
			log.Fatalf("owner command failed: %v", err)
		}
		return
	}

	mux := http.NewServeMux()
	registerHandlers(mux, svc, repo, userClient, contentClient, gigClient, verificationClient, cfg)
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func registerHandlers(
	mux *http.ServeMux,
	svc *service.Service,
	repo *repository.Repository,
	userClient *client.UserClient,
	contentClient *client.ContentClient,
	gigClient *client.GigClient,
	verificationClient *client.VerificationClient,
	cfg *config.Config,
) {
	sessionPath, sessionHandler := adminv1connect.NewAdminSessionServiceHandler(handler.NewSessionHandler(svc))
	staffPath, staffHandler := adminv1connect.NewAdminStaffServiceHandler(handler.NewStaffHandler(svc, repo))
	userPath, userHandler := adminv1connect.NewAdminUserServiceHandler(handler.NewUserHandler(svc, userClient))
	verificationPath, verificationHandler := adminv1connect.NewAdminVerificationServiceHandler(handler.NewVerificationHandler(svc, verificationClient))
	contentPath, contentHandler := adminv1connect.NewAdminContentServiceHandler(handler.NewContentHandler(svc, contentClient))
	gigPath, gigHandler := adminv1connect.NewAdminGigServiceHandler(handler.NewGigHandler(svc, gigClient))
	metricsPath, metricsHandler := adminv1connect.NewAdminMetricsServiceHandler(handler.NewMetricsHandler(svc, userClient, contentClient, gigClient, verificationClient))

	mux.Handle(sessionPath, sessionHandler)
	mux.Handle(staffPath, staffHandler)
	mux.Handle(userPath, userHandler)
	mux.Handle(verificationPath, verificationHandler)
	mux.Handle(contentPath, contentHandler)
	mux.Handle(gigPath, gigHandler)
	mux.Handle(metricsPath, metricsHandler)

	if cfg.Service.EnableReflection {
		reflector := grpcreflect.NewStaticReflector(
			adminv1connect.AdminSessionServiceName,
			adminv1connect.AdminStaffServiceName,
			adminv1connect.AdminUserServiceName,
			adminv1connect.AdminVerificationServiceName,
			adminv1connect.AdminContentServiceName,
			adminv1connect.AdminGigServiceName,
			adminv1connect.AdminMetricsServiceName,
		)
		mux.Handle(grpcreflect.NewHandlerV1(reflector))
		mux.Handle(grpcreflect.NewHandlerV1Alpha(reflector))
	}
}

func runOwnerCLI(ctx context.Context, repo *repository.Repository, userClient *client.UserClient, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: owner grant --user-id UUID | owner revoke --user-id UUID")
	}
	switch args[0] {
	case "grant":
		fs := flag.NewFlagSet("owner grant", flag.ContinueOnError)
		userID := fs.String("user-id", "", "user id to grant owner access")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return grantOwner(ctx, repo, userClient, *userID)
	case "revoke":
		fs := flag.NewFlagSet("owner revoke", flag.ContinueOnError)
		userID := fs.String("user-id", "", "user id to revoke owner access")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return revokeOwner(ctx, repo, userClient, *userID)
	default:
		return fmt.Errorf("unknown owner subcommand %q", args[0])
	}
}

func grantOwner(ctx context.Context, repo *repository.Repository, userClient *client.UserClient, rawUserID string) error {
	userID, err := uuid.Parse(strings.TrimSpace(rawUserID))
	if err != nil {
		return fmt.Errorf("invalid user id: %w", err)
	}
	user, err := userClient.GetUser(ctx, userID.String())
	if err != nil {
		return err
	}
	displayName := strings.TrimSpace(user.GetFirstName() + " " + user.GetLastName())
	if displayName == "" {
		displayName = user.GetUsername()
	}
	staff, err := repo.CreateStaff(ctx, &models.StaffMember{
		UserID:      userID,
		Email:       user.GetEmail(),
		DisplayName: displayName,
		RoleKey:     models.RoleOwner,
		Status:      models.StatusActive,
		MFARequired: true,
	})
	if err != nil {
		return err
	}
	_, err = userClient.SetUserRole(ctx, &userv1.SetUserRoleRequest{
		UserId:  userID.String(),
		NewRole: userv1.UserRole_USER_ROLE_SUPER_ADMIN,
		Context: &userv1.StaffActorContext{
			ActorUserId:       userID.String(),
			ActorRoleSnapshot: models.RoleOwner,
			ReasonCode:        "owner_cli",
			Reason:            "owner account granted from admin-service CLI",
		},
	})
	if err != nil {
		return err
	}
	if err := recordOwnerCLIAudit(ctx, repo, staff, "owner.grant_cli", "owner account granted from admin-service CLI", nil, service.StaffAuditSnapshot(staff)); err != nil {
		return err
	}
	log.Printf("owner granted: staff_id=%s user_id=%s", staff.ID, staff.UserID)
	return nil
}

func revokeOwner(ctx context.Context, repo *repository.Repository, userClient *client.UserClient, rawUserID string) error {
	userID, err := uuid.Parse(strings.TrimSpace(rawUserID))
	if err != nil {
		return fmt.Errorf("invalid user id: %w", err)
	}
	staff, err := repo.GetStaffByUserID(ctx, userID)
	if err != nil {
		return err
	}
	if staff == nil || staff.RoleKey != models.RoleOwner {
		return sql.ErrNoRows
	}
	updated, err := repo.UpdateStaffStatus(ctx, staff.ID, models.StatusRevoked, userID)
	if err != nil {
		return err
	}
	if err := repo.RevokeStaffSessions(ctx, staff.ID, userID); err != nil {
		return err
	}
	_, err = userClient.SetUserRole(ctx, &userv1.SetUserRoleRequest{
		UserId:  userID.String(),
		NewRole: userv1.UserRole_USER_ROLE_USER,
		Context: &userv1.StaffActorContext{
			ActorUserId:       userID.String(),
			ActorRoleSnapshot: models.RoleOwner,
			ReasonCode:        "owner_cli",
			Reason:            "owner account revoked from admin-service CLI",
		},
	})
	if err != nil {
		return err
	}
	if err := recordOwnerCLIAudit(ctx, repo, staff, "owner.revoke_cli", "owner account revoked from admin-service CLI", service.StaffAuditSnapshot(staff), service.StaffAuditSnapshot(updated)); err != nil {
		return err
	}
	log.Printf("owner revoked: staff_id=%s user_id=%s", staff.ID, staff.UserID)
	return nil
}

func recordOwnerCLIAudit(ctx context.Context, repo *repository.Repository, staff *models.StaffMember, action, reason string, before, after any) error {
	if staff == nil {
		return nil
	}
	return repo.CreateAuditLog(ctx, &models.AuditLog{
		ActorUserID:  repository.NewNullUUID(staff.UserID),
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
			"target_user_id": staff.UserID.String(),
			"cli_managed":    true,
		}),
	})
}
