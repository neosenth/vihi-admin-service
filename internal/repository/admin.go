package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type StaffListFilter struct {
	Query  string
	Role   string
	Status string
	Limit  int
	Offset int
}

type Repository struct {
	db *sqlx.DB
}

func New(db *sqlx.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetStaffByLinkedUserID(ctx context.Context, userID uuid.UUID) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `SELECT * FROM admin_staff_members WHERE linked_user_id = $1`, userID)
	return staffOrNil(staff, err)
}

func (r *Repository) GetStaffByEmail(ctx context.Context, email string) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `
		SELECT * FROM admin_staff_members
		WHERE LOWER(email) = LOWER($1)
		ORDER BY CASE WHEN status = 'revoked' THEN 1 ELSE 0 END, created_at DESC
		LIMIT 1`, strings.TrimSpace(email))
	return staffOrNil(staff, err)
}

func (r *Repository) GetStaffByID(ctx context.Context, id uuid.UUID) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `SELECT * FROM admin_staff_members WHERE id = $1`, id)
	return staffOrNil(staff, err)
}

func staffOrNil(staff *models.StaffMember, err error) (*models.StaffMember, error) {
	if err == nil {
		return staff, nil
	}
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return nil, err
}

func (r *Repository) ListStaff(ctx context.Context, filter StaffListFilter) ([]*models.StaffMember, int64, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 5)
	addArg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if strings.TrimSpace(filter.Query) != "" {
		p := addArg("%" + strings.TrimSpace(filter.Query) + "%")
		where = append(where, "(email ILIKE "+p+" OR display_name ILIKE "+p+")")
	}
	if strings.TrimSpace(filter.Role) != "" {
		where = append(where, "role_key = "+addArg(filter.Role))
	}
	if strings.TrimSpace(filter.Status) != "" {
		where = append(where, "status = "+addArg(filter.Status))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, "SELECT COUNT(*) FROM admin_staff_members"+whereSQL, args...); err != nil {
		return nil, 0, err
	}
	limitParam := addArg(filter.Limit)
	offsetParam := addArg(filter.Offset)
	query := "SELECT * FROM admin_staff_members" + whereSQL + " ORDER BY created_at DESC LIMIT " + limitParam + " OFFSET " + offsetParam
	staff := []*models.StaffMember{}
	if err := r.db.SelectContext(ctx, &staff, query, args...); err != nil {
		return nil, 0, err
	}
	return staff, total, nil
}

func (r *Repository) CreateStaff(ctx context.Context, staff *models.StaffMember) (*models.StaffMember, error) {
	email := strings.ToLower(strings.TrimSpace(staff.Email))
	existing, err := r.GetStaffByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		out := &models.StaffMember{}
		err := r.db.GetContext(ctx, out, `
			UPDATE admin_staff_members
			SET email = $2,
			    display_name = $3,
			    role_key = $4,
			    status = $5,
			    mfa_required = $6,
			    password_hash = CASE WHEN $7 <> '' THEN $7 ELSE password_hash END,
			    password_reset_required = CASE WHEN $7 <> '' THEN $8 ELSE password_reset_required END,
			    password_updated_at = CASE WHEN $7 <> '' THEN NOW() ELSE password_updated_at END,
			    failed_login_count = 0,
			    locked_until = NULL,
			    created_by = COALESCE(created_by, $9),
			    updated_at = NOW()
			WHERE id = $1
			RETURNING *`,
			existing.ID, email, staff.DisplayName, staff.RoleKey, staff.Status, staff.MFARequired,
			staff.PasswordHash, staff.PasswordResetRequired, nullUUIDValue(staff.CreatedBy))
		return staffOrNil(out, err)
	}
	query := `
		INSERT INTO admin_staff_members (
			linked_user_id, email, display_name, role_key, status, mfa_required,
			password_hash, password_reset_required, password_updated_at, created_by
		)
		VALUES (
			:linked_user_id, :email, :display_name, :role_key, :status, :mfa_required,
			:password_hash, :password_reset_required,
			CASE WHEN :password_hash <> '' THEN NOW() ELSE NULL END,
			:created_by
		)
		RETURNING *`
	staff.Email = email
	rows, err := r.db.NamedQueryContext(ctx, query, staff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if rows.Next() {
		out := &models.StaffMember{}
		if err := rows.StructScan(out); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, sql.ErrNoRows
}

func (r *Repository) UpdateStaffRole(ctx context.Context, id uuid.UUID, role string) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `
		UPDATE admin_staff_members
		SET role_key = $2, updated_at = NOW()
		WHERE id = $1 AND status <> 'revoked'
		RETURNING *`, id, role)
	return staffOrNil(staff, err)
}

func (r *Repository) UpdateStaffStatus(ctx context.Context, id uuid.UUID, status string, actorUserID uuid.UUID) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `
		UPDATE admin_staff_members
		SET status = $2,
		    suspended_at = CASE WHEN $2 = 'suspended' THEN NOW() ELSE suspended_at END,
		    suspended_by = CASE WHEN $2 = 'suspended' THEN $3 ELSE suspended_by END,
		    revoked_at = CASE WHEN $2 = 'revoked' THEN NOW() ELSE revoked_at END,
		    revoked_by = CASE WHEN $2 = 'revoked' THEN $3 ELSE revoked_by END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING *`, id, status, actorUserID)
	return staffOrNil(staff, err)
}

func (r *Repository) CountActiveOwners(ctx context.Context) (int64, error) {
	var count int64
	err := r.db.GetContext(ctx, &count, `
		SELECT COUNT(*)
		FROM admin_staff_members
		WHERE role_key = 'owner' AND status = 'active'`)
	return count, err
}

func (r *Repository) UpdateStaffPassword(ctx context.Context, id uuid.UUID, passwordHash string, resetRequired bool) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `
		UPDATE admin_staff_members
		SET password_hash = $2,
		    password_reset_required = $3,
		    password_updated_at = NOW(),
		    failed_login_count = 0,
		    locked_until = NULL,
		    updated_at = NOW()
		WHERE id = $1 AND status <> 'revoked'
		RETURNING *`, id, passwordHash, resetRequired)
	return staffOrNil(staff, err)
}

func (r *Repository) SetStaffPasswordResetRequired(ctx context.Context, id uuid.UUID, required bool) (*models.StaffMember, error) {
	staff := &models.StaffMember{}
	err := r.db.GetContext(ctx, staff, `
		UPDATE admin_staff_members
		SET password_reset_required = $2, updated_at = NOW()
		WHERE id = $1 AND status <> 'revoked'
		RETURNING *`, id, required)
	return staffOrNil(staff, err)
}

func (r *Repository) UpdateLoginFailure(ctx context.Context, id uuid.UUID, failedCount int, lockedUntil sql.NullTime) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE admin_staff_members
		SET failed_login_count = $2,
		    locked_until = $3,
		    updated_at = NOW()
		WHERE id = $1`, id, failedCount, lockedUntil)
	return err
}

func (r *Repository) ClearLoginFailures(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE admin_staff_members
		SET failed_login_count = 0,
		    locked_until = NULL,
		    updated_at = NOW()
		WHERE id = $1`, id)
	return err
}

func (r *Repository) RevokeTOTPCredential(ctx context.Context, staffID uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE admin_totp_credentials
		SET status = 'revoked',
		    revoked_at = NOW(),
		    updated_at = NOW()
		WHERE staff_member_id = $1 AND status <> 'revoked'`, staffID)
	return err
}

func (r *Repository) TouchStaffLogin(ctx context.Context, staffID uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `UPDATE admin_staff_members SET last_admin_login_at = NOW(), updated_at = NOW() WHERE id = $1`, staffID)
	return err
}

func (r *Repository) GetTOTPCredential(ctx context.Context, staffID uuid.UUID) (*models.TOTPCredential, error) {
	cred := &models.TOTPCredential{}
	err := r.db.GetContext(ctx, cred, `SELECT * FROM admin_totp_credentials WHERE staff_member_id = $1 AND status <> 'revoked'`, staffID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return cred, err
}

func (r *Repository) UpsertPendingTOTPCredential(ctx context.Context, staffID uuid.UUID, ciphertext, issuer, label string) (*models.TOTPCredential, error) {
	cred := &models.TOTPCredential{}
	err := r.db.GetContext(ctx, cred, `
		INSERT INTO admin_totp_credentials (staff_member_id, secret_ciphertext, issuer, label, status)
		VALUES ($1, $2, $3, $4, 'pending')
		ON CONFLICT (staff_member_id) DO UPDATE SET
			secret_ciphertext = EXCLUDED.secret_ciphertext,
			issuer = EXCLUDED.issuer,
			label = EXCLUDED.label,
			status = 'pending',
			verified_at = NULL,
			revoked_at = NULL,
			updated_at = NOW()
		RETURNING *`, staffID, ciphertext, issuer, label)
	return cred, err
}

func (r *Repository) ActivateTOTPCredential(ctx context.Context, staffID uuid.UUID) (*models.TOTPCredential, error) {
	cred := &models.TOTPCredential{}
	err := r.db.GetContext(ctx, cred, `
		UPDATE admin_totp_credentials
		SET status = 'active', verified_at = NOW(), updated_at = NOW()
		WHERE staff_member_id = $1 AND status = 'pending'
		RETURNING *`, staffID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return cred, err
}

func (r *Repository) CreateLoginChallenge(ctx context.Context, challenge *models.LoginChallenge) (*models.LoginChallenge, error) {
	out := &models.LoginChallenge{}
	err := r.db.GetContext(ctx, out, `
		INSERT INTO admin_login_challenges (challenge_hash, staff_member_id, expires_at)
		VALUES ($1, $2, $3)
		RETURNING *`, challenge.ChallengeHash, challenge.StaffMemberID, challenge.ExpiresAt)
	return out, err
}

func (r *Repository) GetLoginChallenge(ctx context.Context, challengeHash string) (*models.LoginChallenge, error) {
	challenge := &models.LoginChallenge{}
	err := r.db.GetContext(ctx, challenge, `
		SELECT * FROM admin_login_challenges
		WHERE challenge_hash = $1 AND consumed_at IS NULL AND expires_at > NOW()`, challengeHash)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return challenge, err
}

func (r *Repository) ConsumeLoginChallenge(ctx context.Context, id uuid.UUID) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE admin_login_challenges
		SET consumed_at = NOW()
		WHERE id = $1 AND consumed_at IS NULL AND expires_at > NOW()`, id)
	if err != nil {
		return err
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *Repository) CreateSession(ctx context.Context, session *models.Session) (*models.Session, error) {
	out := &models.Session{}
	err := r.db.GetContext(ctx, out, `
		INSERT INTO admin_sessions (staff_member_id, session_token_hash, mfa_method, ip_address, user_agent, expires_at)
		VALUES ($1, $2, $3, NULLIF($4, '')::inet, $5, $6)
		RETURNING *`, session.StaffMemberID, session.SessionTokenHash, session.MFAMethod, session.IPAddress.String, session.UserAgent, session.ExpiresAt)
	return out, err
}

func (r *Repository) GetSessionByHash(ctx context.Context, tokenHash string) (*models.Session, error) {
	session := &models.Session{}
	err := r.db.GetContext(ctx, session, `
		SELECT * FROM admin_sessions
		WHERE session_token_hash = $1 AND revoked_at IS NULL AND expires_at > NOW()`, tokenHash)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, _ = r.db.ExecContext(ctx, `UPDATE admin_sessions SET last_seen_at = NOW() WHERE id = $1`, session.ID)
	return session, nil
}

func (r *Repository) RevokeSession(ctx context.Context, sessionID uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `UPDATE admin_sessions SET revoked_at = NOW() WHERE id = $1`, sessionID)
	return err
}

func (r *Repository) RevokeStaffSessions(ctx context.Context, staffID uuid.UUID, revokedBy uuid.UUID) error {
	_, err := r.db.ExecContext(ctx, `UPDATE admin_sessions SET revoked_at = NOW(), revoked_by = $2 WHERE staff_member_id = $1 AND revoked_at IS NULL`, staffID, revokedBy)
	return err
}

func (r *Repository) CreateAuditLog(ctx context.Context, log *models.AuditLog) error {
	if log.BeforeJSON == "" {
		log.BeforeJSON = "{}"
	}
	if log.AfterJSON == "" {
		log.AfterJSON = "{}"
	}
	if log.Metadata == "" {
		log.Metadata = "{}"
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO admin_audit_logs (
			request_id, actor_user_id, actor_staff_id, actor_role_key,
			action, target_type, target_id, reason_code, reason,
			before_json, after_json, metadata, ip_address, user_agent
		)
		VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8, $9,
			CAST($10 AS jsonb), CAST($11 AS jsonb), CAST($12 AS jsonb),
			CAST(NULLIF($13, '') AS inet), $14
		)`,
		log.RequestID, nullUUIDValue(log.ActorUserID), nullUUIDValue(log.ActorStaffID), log.ActorRoleKey,
		log.Action, log.TargetType, log.TargetID, log.ReasonCode, log.Reason,
		log.BeforeJSON, log.AfterJSON, log.Metadata, log.IPAddress.String, log.UserAgent)
	return err
}

func JSON(value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func NotFound(name string) error {
	return fmt.Errorf("%s not found", name)
}

func NewNullUUID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}

func nullUUIDValue(id uuid.NullUUID) any {
	if !id.Valid || id.UUID == uuid.Nil {
		return nil
	}
	return id.UUID
}

func NewNullString(value string) sql.NullString {
	return sql.NullString{String: strings.TrimSpace(value), Valid: strings.TrimSpace(value) != ""}
}

func NewNullIP(value string) sql.NullString {
	return NewNullString(value)
}

func ExpiresAfter(d time.Duration) time.Time {
	return time.Now().UTC().Add(d)
}
