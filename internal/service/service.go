package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/client"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/config"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
)

var (
	ErrUnauthenticated       = errors.New("unauthenticated")
	ErrPermissionDenied      = errors.New("permission denied")
	ErrNotFound              = errors.New("not found")
	ErrInvalidArgument       = errors.New("invalid argument")
	ErrPasswordResetRequired = errors.New("password reset required")
)

type Service struct {
	cfg                *config.Config
	repo               *repository.Repository
	userClient         *client.UserClient
	verificationClient *client.VerificationClient
}

type AuthenticatedSession struct {
	Session *models.Session
	Staff   *models.StaffMember
}

func New(cfg *config.Config, repo *repository.Repository, userClient *client.UserClient, verificationClient *client.VerificationClient) *Service {
	return &Service{cfg: cfg, repo: repo, userClient: userClient, verificationClient: verificationClient}
}

func (s *Service) StartPasswordLogin(ctx context.Context, email, password string) (*models.LoginChallenge, string, *models.StaffMember, bool, error) {
	email = normalizeEmail(email)
	if email == "" || strings.TrimSpace(password) == "" {
		return nil, "", nil, false, ErrInvalidArgument
	}
	staff, err := s.repo.GetStaffByEmail(ctx, email)
	if err != nil {
		return nil, "", nil, false, err
	}
	if staff == nil || staff.Status != models.StatusActive {
		return nil, "", nil, false, ErrPermissionDenied
	}
	if staff.LockedUntil.Valid && staff.LockedUntil.Time.After(time.Now().UTC()) {
		return nil, "", nil, false, ErrUnauthenticated
	}
	if !VerifyPassword(password, staff.PasswordHash) {
		s.recordFailedLogin(ctx, staff)
		return nil, "", nil, false, ErrUnauthenticated
	}
	if err := s.repo.ClearLoginFailures(ctx, staff.ID); err != nil {
		return nil, "", nil, false, err
	}
	challengeToken, err := randomToken(32)
	if err != nil {
		return nil, "", nil, false, err
	}
	challenge, err := s.repo.CreateLoginChallenge(ctx, &models.LoginChallenge{
		ChallengeHash: hashToken(challengeToken),
		StaffMemberID: staff.ID,
		ExpiresAt:     repository.ExpiresAfter(s.cfg.Admin.LoginChallengeTTL),
	})
	if err != nil {
		return nil, "", nil, false, err
	}
	cred, err := s.repo.GetTOTPCredential(ctx, staff.ID)
	if err != nil {
		return nil, "", nil, false, err
	}
	return challenge, challengeToken, staff, cred != nil && cred.Status == models.TOTPStatusActive, nil
}

func (s *Service) recordFailedLogin(ctx context.Context, staff *models.StaffMember) {
	if staff == nil {
		return
	}
	count := staff.FailedLoginCount + 1
	lockedUntil := sql.NullTime{}
	if count >= loginFailureThreshold {
		count = loginFailureThreshold
		lockedUntil = sql.NullTime{Time: time.Now().UTC().Add(loginLockMinutes * time.Minute), Valid: true}
	}
	_ = s.repo.UpdateLoginFailure(ctx, staff.ID, count, lockedUntil)
}

func (s *Service) challengeByPresentedID(ctx context.Context, challengeID string) (*models.LoginChallenge, error) {
	return s.repo.GetLoginChallenge(ctx, hashToken(challengeID))
}

func (s *Service) EnrollTOTP(ctx context.Context, challengeID string) (*models.TOTPCredential, string, string, error) {
	challenge, err := s.challengeByPresentedID(ctx, challengeID)
	if err != nil {
		return nil, "", "", err
	}
	if challenge == nil {
		return nil, "", "", ErrUnauthenticated
	}
	staff, err := s.repo.GetStaffByID(ctx, challenge.StaffMemberID)
	if err != nil {
		return nil, "", "", err
	}
	if staff == nil || staff.Status != models.StatusActive {
		return nil, "", "", ErrPermissionDenied
	}
	label := staff.Email
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      s.cfg.Admin.TOTPIssuer,
		AccountName: label,
		Period:      30,
		SecretSize:  20,
	})
	if err != nil {
		return nil, "", "", err
	}
	ciphertext, err := encryptSecret(s.cfg.Admin.SecretEncryptionKey, key.Secret())
	if err != nil {
		return nil, "", "", err
	}
	cred, err := s.repo.UpsertPendingTOTPCredential(ctx, staff.ID, ciphertext, s.cfg.Admin.TOTPIssuer, label)
	if err != nil {
		return nil, "", "", err
	}
	return cred, key.URL(), key.Secret(), nil
}

func (s *Service) CompleteTOTPLogin(ctx context.Context, challengeID, code, ip, userAgent string, enrolling bool) (*models.Session, string, *models.StaffMember, error) {
	challenge, err := s.challengeByPresentedID(ctx, challengeID)
	if err != nil {
		return nil, "", nil, err
	}
	if challenge == nil {
		return nil, "", nil, ErrUnauthenticated
	}
	staff, err := s.repo.GetStaffByID(ctx, challenge.StaffMemberID)
	if err != nil {
		return nil, "", nil, err
	}
	if staff == nil || staff.Status != models.StatusActive {
		return nil, "", nil, ErrPermissionDenied
	}
	cred, err := s.repo.GetTOTPCredential(ctx, staff.ID)
	if err != nil {
		return nil, "", nil, err
	}
	if cred == nil {
		return nil, "", nil, ErrPermissionDenied
	}
	if enrolling && cred.Status != models.TOTPStatusPending {
		return nil, "", nil, ErrInvalidArgument
	}
	if !enrolling && cred.Status != models.TOTPStatusActive {
		return nil, "", nil, ErrPermissionDenied
	}
	secret, err := decryptSecret(s.cfg.Admin.SecretEncryptionKey, cred.SecretCiphertext)
	if err != nil {
		return nil, "", nil, err
	}
	if !totp.Validate(strings.TrimSpace(code), secret) {
		return nil, "", nil, ErrUnauthenticated
	}
	if enrolling {
		if cred, err = s.repo.ActivateTOTPCredential(ctx, staff.ID); err != nil {
			return nil, "", nil, err
		}
		if cred == nil {
			return nil, "", nil, ErrUnauthenticated
		}
	}
	token, err := randomToken(32)
	if err != nil {
		return nil, "", nil, err
	}
	session, err := s.repo.CreateSession(ctx, &models.Session{
		StaffMemberID:    staff.ID,
		SessionTokenHash: hashToken(token),
		MFAMethod:        "totp",
		IPAddress:        repository.NewNullIP(ip),
		UserAgent:        userAgent,
		ExpiresAt:        repository.ExpiresAfter(s.cfg.Admin.SessionTTL),
	})
	if err != nil {
		return nil, "", nil, err
	}
	_ = s.repo.ConsumeLoginChallenge(ctx, challenge.ID)
	_ = s.repo.TouchStaffLogin(ctx, staff.ID)
	return session, token, staff, nil
}

func (s *Service) ChangeOwnPassword(ctx context.Context, auth *AuthenticatedSession, currentPassword, newPassword string) (*models.StaffMember, error) {
	if auth == nil || auth.Staff == nil || auth.Staff.Status != models.StatusActive {
		return nil, ErrPermissionDenied
	}
	if !VerifyPassword(currentPassword, auth.Staff.PasswordHash) {
		return nil, ErrUnauthenticated
	}
	if strings.TrimSpace(currentPassword) == strings.TrimSpace(newPassword) {
		return nil, fmt.Errorf("%w: new password must be different", ErrInvalidArgument)
	}
	passwordHash, err := HashPassword(newPassword)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidArgument, err)
	}
	staff, err := s.repo.UpdateStaffPassword(ctx, auth.Staff.ID, passwordHash, false)
	if err != nil {
		return nil, err
	}
	if staff == nil {
		return nil, ErrNotFound
	}
	return staff, nil
}

func (s *Service) AuthenticateRequest(ctx context.Context, header http.Header) (*AuthenticatedSession, error) {
	auth := strings.TrimSpace(header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return nil, ErrUnauthenticated
	}
	token := strings.TrimSpace(auth[len("Bearer "):])
	if token == "" {
		return nil, ErrUnauthenticated
	}
	session, err := s.repo.GetSessionByHash(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, ErrUnauthenticated
	}
	staff, err := s.repo.GetStaffByID(ctx, session.StaffMemberID)
	if err != nil {
		return nil, err
	}
	if staff == nil || staff.Status != models.StatusActive {
		return nil, ErrPermissionDenied
	}
	return &AuthenticatedSession{Session: session, Staff: staff}, nil
}

func (s *Service) Logout(ctx context.Context, session *models.Session) error {
	if session == nil {
		return nil
	}
	return s.repo.RevokeSession(ctx, session.ID)
}

func (s *Service) RequireAny(staff *models.StaffMember, roles ...string) error {
	if staff == nil || staff.Status != models.StatusActive {
		return ErrPermissionDenied
	}
	if staff.PasswordResetRequired {
		return ErrPasswordResetRequired
	}
	for _, role := range roles {
		if staff.RoleKey == role {
			return nil
		}
	}
	return ErrPermissionDenied
}

func (s *Service) StaffActorContext(staff *models.StaffMember, reasonCode, reason, requestID string) *userv1.StaffActorContext {
	return &userv1.StaffActorContext{
		ActorStaffId:      staff.ID.String(),
		ActorEmail:        staff.Email,
		ActorDisplayName:  staff.DisplayName,
		ActorRoleSnapshot: staff.RoleKey,
		ReasonCode:        strings.TrimSpace(reasonCode),
		Reason:            strings.TrimSpace(reason),
		RequestId:         strings.TrimSpace(requestID),
	}
}

func AdminRoleToKey(role adminv1.AdminRole) string {
	switch role {
	case adminv1.AdminRole_ADMIN_ROLE_OWNER:
		return models.RoleOwner
	case adminv1.AdminRole_ADMIN_ROLE_SUPER_ADMIN:
		return models.RoleSuperAdmin
	case adminv1.AdminRole_ADMIN_ROLE_ADMIN:
		return models.RoleAdmin
	case adminv1.AdminRole_ADMIN_ROLE_MODERATOR:
		return models.RoleModerator
	case adminv1.AdminRole_ADMIN_ROLE_VERIFICATION_REVIEWER:
		return models.RoleVerificationReviewer
	case adminv1.AdminRole_ADMIN_ROLE_SUPPORT:
		return models.RoleSupport
	case adminv1.AdminRole_ADMIN_ROLE_ANALYST:
		return models.RoleAnalyst
	default:
		return ""
	}
}

func KeyToAdminRole(role string) adminv1.AdminRole {
	switch role {
	case models.RoleOwner:
		return adminv1.AdminRole_ADMIN_ROLE_OWNER
	case models.RoleSuperAdmin:
		return adminv1.AdminRole_ADMIN_ROLE_SUPER_ADMIN
	case models.RoleAdmin:
		return adminv1.AdminRole_ADMIN_ROLE_ADMIN
	case models.RoleModerator:
		return adminv1.AdminRole_ADMIN_ROLE_MODERATOR
	case models.RoleVerificationReviewer:
		return adminv1.AdminRole_ADMIN_ROLE_VERIFICATION_REVIEWER
	case models.RoleSupport:
		return adminv1.AdminRole_ADMIN_ROLE_SUPPORT
	case models.RoleAnalyst:
		return adminv1.AdminRole_ADMIN_ROLE_ANALYST
	default:
		return adminv1.AdminRole_ADMIN_ROLE_UNSPECIFIED
	}
}

func ValidWebManagedRole(role string) bool {
	switch role {
	case models.RoleSuperAdmin, models.RoleAdmin, models.RoleModerator, models.RoleVerificationReviewer, models.RoleSupport, models.RoleAnalyst:
		return true
	default:
		return false
	}
}

func StatusToProto(status string) adminv1.StaffStatus {
	switch status {
	case models.StatusActive:
		return adminv1.StaffStatus_STAFF_STATUS_ACTIVE
	case models.StatusSuspended:
		return adminv1.StaffStatus_STAFF_STATUS_SUSPENDED
	case models.StatusRevoked:
		return adminv1.StaffStatus_STAFF_STATUS_REVOKED
	default:
		return adminv1.StaffStatus_STAFF_STATUS_UNSPECIFIED
	}
}

func ProtoStatusToKey(status adminv1.StaffStatus) string {
	switch status {
	case adminv1.StaffStatus_STAFF_STATUS_ACTIVE:
		return models.StatusActive
	case adminv1.StaffStatus_STAFF_STATUS_SUSPENDED:
		return models.StatusSuspended
	case adminv1.StaffStatus_STAFF_STATUS_REVOKED:
		return models.StatusRevoked
	default:
		return ""
	}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateStaffEmail(email string) error {
	if email == "" {
		return ErrInvalidArgument
	}
	_, err := mail.ParseAddress(email)
	if err != nil {
		return fmt.Errorf("%w: invalid email", ErrInvalidArgument)
	}
	return nil
}

func (s *Service) CreateStaffAccount(ctx context.Context, actor *models.StaffMember, email, displayName, role string, reasonCode, reason, requestID string) (*models.StaffMember, string, error) {
	if err := s.RequireAny(actor, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, "", err
	}
	if !ValidWebManagedRole(role) {
		return nil, "", ErrInvalidArgument
	}
	email = normalizeEmail(email)
	if err := validateStaffEmail(email); err != nil {
		return nil, "", err
	}
	tempPassword, err := GenerateTemporaryPassword()
	if err != nil {
		return nil, "", err
	}
	passwordHash, err := HashPassword(tempPassword)
	if err != nil {
		return nil, "", err
	}
	staff, err := s.repo.CreateStaff(ctx, &models.StaffMember{
		Email:                 email,
		DisplayName:           strings.TrimSpace(displayName),
		RoleKey:               role,
		Status:                models.StatusActive,
		MFARequired:           true,
		PasswordHash:          passwordHash,
		PasswordResetRequired: true,
		CreatedBy:             repository.NewNullUUID(actor.ID),
	})
	if err != nil {
		return nil, "", err
	}
	if err := s.recordAuditForStaffActor(ctx, actor, AuditRecord{
		RequestID:  requestID,
		Action:     "staff.create",
		TargetType: "staff_member",
		TargetID:   staff.ID.String(),
		ReasonCode: reasonCode,
		Reason:     reason,
		After:      StaffAuditSnapshot(staff),
		Metadata: map[string]any{
			"role_key": role,
			"email":    email,
		},
	}); err != nil {
		return nil, "", err
	}
	return staff, tempPassword, nil
}

func (s *Service) UpdateStaffRole(ctx context.Context, actor *models.StaffMember, staffID uuid.UUID, role string, reasonCode, reason, requestID string) (*models.StaffMember, error) {
	if err := s.RequireAny(actor, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, err
	}
	if !ValidWebManagedRole(role) {
		return nil, ErrInvalidArgument
	}
	target, err := s.repo.GetStaffByID(ctx, staffID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrNotFound
	}
	if target.RoleKey == models.RoleOwner {
		return nil, ErrPermissionDenied
	}
	updated, err := s.repo.UpdateStaffRole(ctx, staffID, role)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrNotFound
	}
	if err := s.recordAuditForStaffActor(ctx, actor, AuditRecord{
		RequestID:  requestID,
		Action:     "staff.update_role",
		TargetType: "staff_member",
		TargetID:   updated.ID.String(),
		ReasonCode: reasonCode,
		Reason:     reason,
		Before:     StaffAuditSnapshot(target),
		After:      StaffAuditSnapshot(updated),
		Metadata: map[string]any{
			"old_role_key": target.RoleKey,
			"new_role_key": updated.RoleKey,
		},
	}); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) ChangeStaffStatus(ctx context.Context, actor *models.StaffMember, staffID uuid.UUID, status string, reasonCode, reason, requestID string) (*models.StaffMember, error) {
	if err := s.RequireAny(actor, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, err
	}
	target, err := s.repo.GetStaffByID(ctx, staffID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrNotFound
	}
	if target.RoleKey == models.RoleOwner {
		return nil, ErrPermissionDenied
	}
	// Revocation is terminal: a revoked staff member cannot be reinstated.
	if status == models.StatusActive && target.Status == models.StatusRevoked {
		return nil, fmt.Errorf("%w: revoked staff access cannot be reinstated", ErrInvalidArgument)
	}
	updated, err := s.repo.UpdateStaffStatus(ctx, staffID, status, actor.ID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrNotFound
	}
	if status != models.StatusActive {
		_ = s.repo.RevokeStaffSessions(ctx, staffID, actor.ID)
	}
	action := "staff.update_status"
	if status == models.StatusActive {
		action = "staff.reinstate"
	}
	if status == models.StatusSuspended {
		action = "staff.suspend"
	}
	if status == models.StatusRevoked {
		action = "staff.revoke"
	}
	if err := s.recordAuditForStaffActor(ctx, actor, AuditRecord{
		RequestID:  requestID,
		Action:     action,
		TargetType: "staff_member",
		TargetID:   updated.ID.String(),
		ReasonCode: reasonCode,
		Reason:     reason,
		Before:     StaffAuditSnapshot(target),
		After:      StaffAuditSnapshot(updated),
		Metadata: map[string]any{
			"old_status": target.Status,
			"new_status": updated.Status,
		},
	}); err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *Service) ResetStaffPassword(ctx context.Context, actor *models.StaffMember, staffID uuid.UUID, reasonCode, reason, requestID string) (*models.StaffMember, string, error) {
	if err := s.RequireAny(actor, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, "", err
	}
	target, err := s.repo.GetStaffByID(ctx, staffID)
	if err != nil {
		return nil, "", err
	}
	if target == nil {
		return nil, "", ErrNotFound
	}
	if target.RoleKey == models.RoleOwner {
		return nil, "", ErrPermissionDenied
	}
	tempPassword, err := GenerateTemporaryPassword()
	if err != nil {
		return nil, "", err
	}
	passwordHash, err := HashPassword(tempPassword)
	if err != nil {
		return nil, "", err
	}
	updated, err := s.repo.UpdateStaffPassword(ctx, staffID, passwordHash, true)
	if err != nil {
		return nil, "", err
	}
	if updated == nil {
		return nil, "", ErrNotFound
	}
	_ = s.repo.RevokeStaffSessions(ctx, staffID, actor.ID)
	if err := s.recordAuditForStaffActor(ctx, actor, AuditRecord{
		RequestID:  requestID,
		Action:     "staff.reset_password",
		TargetType: "staff_member",
		TargetID:   staffID.String(),
		ReasonCode: reasonCode,
		Reason:     reason,
		Before:     StaffAuditSnapshot(target),
		After:      StaffAuditSnapshot(updated),
	}); err != nil {
		return nil, "", err
	}
	return updated, tempPassword, nil
}

func (s *Service) ResetStaffTOTP(ctx context.Context, actor *models.StaffMember, staffID uuid.UUID, reasonCode, reason, requestID string) (*models.StaffMember, error) {
	if err := s.RequireAny(actor, models.RoleOwner, models.RoleSuperAdmin); err != nil {
		return nil, err
	}
	target, err := s.repo.GetStaffByID(ctx, staffID)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, ErrNotFound
	}
	if target.RoleKey == models.RoleOwner {
		return nil, ErrPermissionDenied
	}
	if err := s.repo.RevokeTOTPCredential(ctx, staffID); err != nil {
		return nil, err
	}
	_ = s.repo.RevokeStaffSessions(ctx, staffID, actor.ID)
	if err := s.recordAuditForStaffActor(ctx, actor, AuditRecord{
		RequestID:  requestID,
		Action:     "staff.reset_totp",
		TargetType: "staff_member",
		TargetID:   staffID.String(),
		ReasonCode: reasonCode,
		Reason:     reason,
		Before:     StaffAuditSnapshot(target),
		After:      StaffAuditSnapshot(target),
	}); err != nil {
		return nil, err
	}
	return target, nil
}

func toNullString(value string) sql.NullString {
	return sql.NullString{String: strings.TrimSpace(value), Valid: strings.TrimSpace(value) != ""}
}

func (s *Service) ClientIPFromHeaders(h http.Header) string {
	if ip := strings.TrimSpace(h.Get("X-Client-IP")); ip != "" {
		return ip
	}
	if raw := strings.TrimSpace(h.Get("X-Forwarded-For")); raw != "" {
		if ip := strings.TrimSpace(strings.Split(raw, ",")[0]); ip != "" {
			return ip
		}
	}
	if ip := strings.TrimSpace(h.Get("X-Real-IP")); ip != "" {
		return ip
	}
	return ""
}

func ErrorToCode(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%T", err)
}
