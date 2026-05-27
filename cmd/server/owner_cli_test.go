package main

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func TestRevokeOwnerRefusesLastActiveOwner(t *testing.T) {
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	staff := models.StaffMember{
		ID:          uuid.New(),
		Email:       "owner@example.com",
		DisplayName: "Owner",
		RoleKey:     models.RoleOwner,
		Status:      models.StatusActive,
		MFARequired: true,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}
	repo := repository.New(sqlx.NewDb(db, "sqlmock"))

	mock.ExpectQuery(`(?s)SELECT \* FROM admin_staff_members\s+WHERE LOWER\(email\) = LOWER\(\$1\)`).
		WithArgs("owner@example.com").
		WillReturnRows(ownerStaffRows(staff))
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\)\s+FROM admin_staff_members\s+WHERE role_key = 'owner' AND status = 'active'`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	err = revokeOwner(context.Background(), repo, "owner@example.com")
	if err == nil || !strings.Contains(err.Error(), "last active owner") {
		t.Fatalf("revokeOwner() error = %v, want last active owner refusal", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
	}
}

func ownerStaffRows(staff models.StaffMember) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id",
		"linked_user_id",
		"email",
		"display_name",
		"role_key",
		"status",
		"title",
		"notes",
		"mfa_required",
		"password_hash",
		"password_reset_required",
		"password_updated_at",
		"failed_login_count",
		"locked_until",
		"created_by",
		"created_at",
		"updated_at",
		"suspended_at",
		"suspended_by",
		"revoked_at",
		"revoked_by",
		"last_admin_login_at",
	}).AddRow(
		staff.ID.String(),
		nullOwnerUUIDValue(staff.LinkedUserID),
		staff.Email,
		staff.DisplayName,
		staff.RoleKey,
		staff.Status,
		staff.Title,
		staff.Notes,
		staff.MFARequired,
		staff.PasswordHash,
		staff.PasswordResetRequired,
		nullOwnerTimeValue(staff.PasswordUpdatedAt),
		staff.FailedLoginCount,
		nullOwnerTimeValue(staff.LockedUntil),
		nullOwnerUUIDValue(staff.CreatedBy),
		staff.CreatedAt,
		staff.UpdatedAt,
		nullOwnerTimeValue(staff.SuspendedAt),
		nullOwnerUUIDValue(staff.SuspendedBy),
		nullOwnerTimeValue(staff.RevokedAt),
		nullOwnerUUIDValue(staff.RevokedBy),
		nullOwnerTimeValue(staff.LastAdminLoginAt),
	)
}

func nullOwnerUUIDValue(value uuid.NullUUID) any {
	if !value.Valid {
		return nil
	}
	return value.UUID.String()
}

func nullOwnerTimeValue(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time
}
