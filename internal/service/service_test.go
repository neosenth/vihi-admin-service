package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"testing"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

func TestTokenHashDoesNotExposeToken(t *testing.T) {
	token := "secret-token"
	first := hashToken(token)
	second := hashToken(token)
	if first == "" || first == token {
		t.Fatalf("hashToken did not hash token")
	}
	if first != second {
		t.Fatalf("hashToken must be stable")
	}
}

func TestEncryptDecryptSecret(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	ciphertext, err := encryptSecret(key, "totp-secret")
	if err != nil {
		t.Fatalf("encryptSecret() error = %v", err)
	}
	if ciphertext == "totp-secret" {
		t.Fatalf("ciphertext exposed plaintext")
	}
	decoded, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil || len(decoded) <= len("totp-secret") {
		t.Fatalf("ciphertext is not base64 gcm payload")
	}
	plaintext, err := decryptSecret(key, ciphertext)
	if err != nil {
		t.Fatalf("decryptSecret() error = %v", err)
	}
	if plaintext != "totp-secret" {
		t.Fatalf("decryptSecret() = %q", plaintext)
	}
}

func TestRoleMappings(t *testing.T) {
	cases := []struct {
		role      string
		adminRole adminv1.AdminRole
		userRole  userv1.UserRole
	}{
		{models.RoleOwner, adminv1.AdminRole_ADMIN_ROLE_OWNER, userv1.UserRole_USER_ROLE_SUPER_ADMIN},
		{models.RoleSuperAdmin, adminv1.AdminRole_ADMIN_ROLE_SUPER_ADMIN, userv1.UserRole_USER_ROLE_SUPER_ADMIN},
		{models.RoleAdmin, adminv1.AdminRole_ADMIN_ROLE_ADMIN, userv1.UserRole_USER_ROLE_ADMIN},
		{models.RoleSupport, adminv1.AdminRole_ADMIN_ROLE_SUPPORT, userv1.UserRole_USER_ROLE_ADMIN},
	}
	for _, tc := range cases {
		if got := KeyToAdminRole(tc.role); got != tc.adminRole {
			t.Fatalf("KeyToAdminRole(%q) = %v", tc.role, got)
		}
		if got := UserRoleForStaffRole(tc.role); got != tc.userRole {
			t.Fatalf("UserRoleForStaffRole(%q) = %v", tc.role, got)
		}
	}
	if ValidWebManagedRole(models.RoleOwner) {
		t.Fatalf("owner must remain CLI-managed only")
	}
}

func TestChangeStaffStatusWritesAuditLog(t *testing.T) {
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	repo := repository.New(sqlx.NewDb(db, "sqlmock"))
	svc := New(nil, repo, nil, nil)

	actor := &models.StaffMember{
		ID:      uuid.New(),
		UserID:  uuid.New(),
		RoleKey: models.RoleSuperAdmin,
		Status:  models.StatusActive,
	}
	target := models.StaffMember{
		ID:          uuid.New(),
		UserID:      uuid.New(),
		Email:       "target@example.com",
		DisplayName: "Target Admin",
		RoleKey:     models.RoleAdmin,
		Status:      models.StatusActive,
		MFARequired: true,
		CreatedAt:   time.Now().UTC().Add(-time.Hour),
		UpdatedAt:   time.Now().UTC().Add(-time.Hour),
	}
	suspended := target
	suspended.Status = models.StatusSuspended
	suspended.UpdatedAt = time.Now().UTC()

	mock.ExpectQuery(`SELECT \* FROM admin_staff_members WHERE id = \$1`).
		WithArgs(target.ID).
		WillReturnRows(staffMemberRows(target))
	mock.ExpectQuery(`(?s)UPDATE admin_staff_members\s+SET status = \$2,.*RETURNING \*`).
		WithArgs(target.ID, models.StatusSuspended, actor.UserID).
		WillReturnRows(staffMemberRows(suspended))
	mock.ExpectExec(`UPDATE admin_sessions SET revoked_at = NOW\(\), revoked_by = \$2 WHERE staff_member_id = \$1 AND revoked_at IS NULL`).
		WithArgs(target.ID, actor.UserID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO admin_audit_logs`).
		WillReturnResult(sqlmock.NewResult(1, 1))

	updated, err := svc.ChangeStaffStatus(context.Background(), actor, target.ID, models.StatusSuspended, "policy", "staff suspended for test", "req-123")
	if err != nil {
		t.Fatalf("ChangeStaffStatus() error = %v", err)
	}
	if updated.Status != models.StatusSuspended {
		t.Fatalf("ChangeStaffStatus() status = %q", updated.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
	}
}

func staffMemberRows(staff models.StaffMember) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id",
		"user_id",
		"email",
		"display_name",
		"role_key",
		"status",
		"title",
		"notes",
		"mfa_required",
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
		staff.UserID.String(),
		staff.Email,
		staff.DisplayName,
		staff.RoleKey,
		staff.Status,
		staff.Title,
		staff.Notes,
		staff.MFARequired,
		nullUUIDValue(staff.CreatedBy),
		staff.CreatedAt,
		staff.UpdatedAt,
		nullTimeValue(staff.SuspendedAt),
		nullUUIDValue(staff.SuspendedBy),
		nullTimeValue(staff.RevokedAt),
		nullUUIDValue(staff.RevokedBy),
		nullTimeValue(staff.LastAdminLoginAt),
	)
}

func nullUUIDValue(value uuid.NullUUID) any {
	if !value.Valid {
		return nil
	}
	return value.UUID.String()
}

func nullTimeValue(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time
}
