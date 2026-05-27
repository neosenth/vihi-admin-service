package repository

import (
	"context"
	"database/sql"
	"testing"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func TestCreateAuditLogUsesPositionalPostgresParams(t *testing.T) {
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	repo := New(sqlx.NewDb(db, "sqlmock"))
	staffID := uuid.New()

	mock.ExpectExec(`(?s)INSERT INTO admin_audit_logs.*CAST\(\$10 AS jsonb\).*CAST\(NULLIF\(\$13, ''\) AS inet\)`).
		WithArgs(
			"req-1",
			nil,
			staffID,
			models.RoleOwner,
			"owner.create_cli",
			"staff_member",
			staffID.String(),
			"owner_cli",
			"owner account created",
			"{}",
			"{}",
			`{"cli_managed":true}`,
			"",
			"",
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateAuditLog(context.Background(), &models.AuditLog{
		RequestID:    "req-1",
		ActorStaffID: NewNullUUID(staffID),
		ActorRoleKey: models.RoleOwner,
		Action:       "owner.create_cli",
		TargetType:   "staff_member",
		TargetID:     staffID.String(),
		ReasonCode:   "owner_cli",
		Reason:       "owner account created",
		Metadata:     `{"cli_managed":true}`,
		IPAddress:    sql.NullString{},
	})
	if err != nil {
		t.Fatalf("CreateAuditLog() error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
	}
}
