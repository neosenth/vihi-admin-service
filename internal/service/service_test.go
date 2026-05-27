package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"testing"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/config"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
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
	}{
		{models.RoleOwner, adminv1.AdminRole_ADMIN_ROLE_OWNER},
		{models.RoleSuperAdmin, adminv1.AdminRole_ADMIN_ROLE_SUPER_ADMIN},
		{models.RoleAdmin, adminv1.AdminRole_ADMIN_ROLE_ADMIN},
		{models.RoleSupport, adminv1.AdminRole_ADMIN_ROLE_SUPPORT},
	}
	for _, tc := range cases {
		if got := KeyToAdminRole(tc.role); got != tc.adminRole {
			t.Fatalf("KeyToAdminRole(%q) = %v", tc.role, got)
		}
	}
	if ValidWebManagedRole(models.RoleOwner) {
		t.Fatalf("owner must remain CLI-managed only")
	}
}

func TestPasswordHashValidationAndTemporaryPassword(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatalf("ValidatePassword accepted a short password")
	}
	temp, err := GenerateTemporaryPassword()
	if err != nil {
		t.Fatalf("GenerateTemporaryPassword() error = %v", err)
	}
	if err := ValidatePassword(temp); err != nil {
		t.Fatalf("temporary password failed validation: %v", err)
	}
	hash, err := HashPassword(temp)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == temp {
		t.Fatalf("HashPassword exposed plaintext")
	}
	if !VerifyPassword(temp, hash) {
		t.Fatalf("VerifyPassword rejected the correct password")
	}
	if VerifyPassword(temp+"x", hash) {
		t.Fatalf("VerifyPassword accepted the wrong password")
	}
}

func TestStartPasswordLoginUsesAdminOwnedPassword(t *testing.T) {
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	password := "AdminPass1!234"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	staff := models.StaffMember{
		ID:           uuid.New(),
		Email:        "owner@example.com",
		DisplayName:  "Owner",
		RoleKey:      models.RoleOwner,
		Status:       models.StatusActive,
		MFARequired:  true,
		PasswordHash: hash,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	repo := repository.New(sqlx.NewDb(db, "sqlmock"))
	svc := New(&config.Config{Admin: config.AdminConfig{LoginChallengeTTL: 10 * time.Minute}}, repo, nil, nil)

	mock.ExpectQuery(`(?s)SELECT \* FROM admin_staff_members\s+WHERE LOWER\(email\) = LOWER\(\$1\)`).
		WithArgs("owner@example.com").
		WillReturnRows(staffMemberRows(staff))
	mock.ExpectExec(`(?s)UPDATE admin_staff_members\s+SET failed_login_count = 0`).
		WithArgs(staff.ID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)INSERT INTO admin_login_challenges \(challenge_hash, staff_member_id, expires_at\)`).
		WithArgs(sqlmock.AnyArg(), staff.ID, sqlmock.AnyArg()).
		WillReturnRows(loginChallengeRows(models.LoginChallenge{
			ID:            uuid.New(),
			ChallengeHash: "hash",
			StaffMemberID: staff.ID,
			ExpiresAt:     time.Now().UTC().Add(10 * time.Minute),
			CreatedAt:     time.Now().UTC(),
		}))
	mock.ExpectQuery(`SELECT \* FROM admin_totp_credentials WHERE staff_member_id = \$1 AND status <> 'revoked'`).
		WithArgs(staff.ID).
		WillReturnError(sql.ErrNoRows)

	challenge, token, gotStaff, enrolled, err := svc.StartPasswordLogin(context.Background(), " Owner@Example.com ", password)
	if err != nil {
		t.Fatalf("StartPasswordLogin() error = %v", err)
	}
	if challenge == nil || token == "" || gotStaff.ID != staff.ID || enrolled {
		t.Fatalf("unexpected login result: challenge=%v token=%q staff=%v enrolled=%v", challenge, token, gotStaff, enrolled)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
	}
}

func TestStartPasswordLoginLocksAfterRepeatedFailure(t *testing.T) {
	sqlx.BindDriver("sqlmock", sqlx.DOLLAR)
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() error = %v", err)
	}
	defer db.Close()

	hash, err := HashPassword("AdminPass1!234")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	staff := models.StaffMember{
		ID:               uuid.New(),
		Email:            "owner@example.com",
		RoleKey:          models.RoleOwner,
		Status:           models.StatusActive,
		MFARequired:      true,
		PasswordHash:     hash,
		FailedLoginCount: loginFailureThreshold - 1,
		CreatedAt:        time.Now().UTC(),
		UpdatedAt:        time.Now().UTC(),
	}

	repo := repository.New(sqlx.NewDb(db, "sqlmock"))
	svc := New(&config.Config{}, repo, nil, nil)

	mock.ExpectQuery(`(?s)SELECT \* FROM admin_staff_members\s+WHERE LOWER\(email\) = LOWER\(\$1\)`).
		WithArgs("owner@example.com").
		WillReturnRows(staffMemberRows(staff))
	mock.ExpectExec(`(?s)UPDATE admin_staff_members\s+SET failed_login_count = \$2,\s+locked_until = \$3`).
		WithArgs(staff.ID, loginFailureThreshold, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	_, _, _, _, err = svc.StartPasswordLogin(context.Background(), "owner@example.com", "WrongPass1!234")
	if err == nil {
		t.Fatalf("StartPasswordLogin() unexpectedly succeeded")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sql expectations: %v", err)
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
		RoleKey: models.RoleSuperAdmin,
		Status:  models.StatusActive,
	}
	target := models.StaffMember{
		ID:          uuid.New(),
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
		WithArgs(target.ID, models.StatusSuspended, actor.ID).
		WillReturnRows(staffMemberRows(suspended))
	mock.ExpectExec(`UPDATE admin_sessions SET revoked_at = NOW\(\), revoked_by = \$2 WHERE staff_member_id = \$1 AND revoked_at IS NULL`).
		WithArgs(target.ID, actor.ID).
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
		nullUUIDValue(staff.LinkedUserID),
		staff.Email,
		staff.DisplayName,
		staff.RoleKey,
		staff.Status,
		staff.Title,
		staff.Notes,
		staff.MFARequired,
		staff.PasswordHash,
		staff.PasswordResetRequired,
		nullTimeValue(staff.PasswordUpdatedAt),
		staff.FailedLoginCount,
		nullTimeValue(staff.LockedUntil),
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

func loginChallengeRows(challenge models.LoginChallenge) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id",
		"challenge_hash",
		"staff_member_id",
		"expires_at",
		"consumed_at",
		"created_at",
	}).AddRow(
		challenge.ID.String(),
		challenge.ChallengeHash,
		challenge.StaffMemberID.String(),
		challenge.ExpiresAt,
		nullTimeValue(challenge.ConsumedAt),
		challenge.CreatedAt,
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
