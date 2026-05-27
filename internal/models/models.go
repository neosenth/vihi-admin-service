package models

import (
	"database/sql"
	"time"

	"github.com/google/uuid"
)

const (
	RoleOwner                = "owner"
	RoleSuperAdmin           = "super_admin"
	RoleAdmin                = "admin"
	RoleModerator            = "moderator"
	RoleVerificationReviewer = "verification_reviewer"
	RoleSupport              = "support"
	RoleAnalyst              = "analyst"

	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusRevoked   = "revoked"

	TOTPStatusPending = "pending"
	TOTPStatusActive  = "active"
	TOTPStatusRevoked = "revoked"
)

type StaffMember struct {
	ID                    uuid.UUID     `db:"id"`
	LinkedUserID          uuid.NullUUID `db:"linked_user_id"`
	Email                 string        `db:"email"`
	DisplayName           string        `db:"display_name"`
	RoleKey               string        `db:"role_key"`
	Status                string        `db:"status"`
	Title                 string        `db:"title"`
	Notes                 string        `db:"notes"`
	MFARequired           bool          `db:"mfa_required"`
	PasswordHash          string        `db:"password_hash"`
	PasswordResetRequired bool          `db:"password_reset_required"`
	PasswordUpdatedAt     sql.NullTime  `db:"password_updated_at"`
	FailedLoginCount      int           `db:"failed_login_count"`
	LockedUntil           sql.NullTime  `db:"locked_until"`
	CreatedBy             uuid.NullUUID `db:"created_by"`
	CreatedAt             time.Time     `db:"created_at"`
	UpdatedAt             time.Time     `db:"updated_at"`
	SuspendedAt           sql.NullTime  `db:"suspended_at"`
	SuspendedBy           uuid.NullUUID `db:"suspended_by"`
	RevokedAt             sql.NullTime  `db:"revoked_at"`
	RevokedBy             uuid.NullUUID `db:"revoked_by"`
	LastAdminLoginAt      sql.NullTime  `db:"last_admin_login_at"`
}

type TOTPCredential struct {
	ID               uuid.UUID    `db:"id"`
	StaffMemberID    uuid.UUID    `db:"staff_member_id"`
	SecretCiphertext string       `db:"secret_ciphertext"`
	Issuer           string       `db:"issuer"`
	Label            string       `db:"label"`
	Status           string       `db:"status"`
	VerifiedAt       sql.NullTime `db:"verified_at"`
	RevokedAt        sql.NullTime `db:"revoked_at"`
	CreatedAt        time.Time    `db:"created_at"`
	UpdatedAt        time.Time    `db:"updated_at"`
}

type LoginChallenge struct {
	ID            uuid.UUID    `db:"id"`
	ChallengeHash string       `db:"challenge_hash"`
	StaffMemberID uuid.UUID    `db:"staff_member_id"`
	ExpiresAt     time.Time    `db:"expires_at"`
	ConsumedAt    sql.NullTime `db:"consumed_at"`
	CreatedAt     time.Time    `db:"created_at"`
}

type Session struct {
	ID               uuid.UUID      `db:"id"`
	StaffMemberID    uuid.UUID      `db:"staff_member_id"`
	SessionTokenHash string         `db:"session_token_hash"`
	MFAMethod        string         `db:"mfa_method"`
	IPAddress        sql.NullString `db:"ip_address"`
	UserAgent        string         `db:"user_agent"`
	CreatedAt        time.Time      `db:"created_at"`
	LastSeenAt       time.Time      `db:"last_seen_at"`
	ExpiresAt        time.Time      `db:"expires_at"`
	RevokedAt        sql.NullTime   `db:"revoked_at"`
	RevokedBy        uuid.NullUUID  `db:"revoked_by"`
}

type AuditLog struct {
	ID           uuid.UUID      `db:"id"`
	RequestID    string         `db:"request_id"`
	ActorUserID  uuid.NullUUID  `db:"actor_user_id"`
	ActorStaffID uuid.NullUUID  `db:"actor_staff_id"`
	ActorRoleKey string         `db:"actor_role_key"`
	Action       string         `db:"action"`
	TargetType   string         `db:"target_type"`
	TargetID     string         `db:"target_id"`
	ReasonCode   string         `db:"reason_code"`
	Reason       string         `db:"reason"`
	BeforeJSON   string         `db:"before_json"`
	AfterJSON    string         `db:"after_json"`
	Metadata     string         `db:"metadata"`
	IPAddress    sql.NullString `db:"ip_address"`
	UserAgent    string         `db:"user_agent"`
	CreatedAt    time.Time      `db:"created_at"`
}
