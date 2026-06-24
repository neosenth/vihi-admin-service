package handler

import (
	"database/sql"
	"net/http"
	"strings"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/service"
	adminv1 "git.xsenth.com/neosenth/vihi-gen-go/admin/v1"
	userv1 "git.xsenth.com/neosenth/vihi-gen-go/user/v1"
	"github.com/google/uuid"
)

func staffToProto(staff *models.StaffMember) *adminv1.AdminStaffMember {
	if staff == nil {
		return nil
	}
	return &adminv1.AdminStaffMember{
		Id:                    staff.ID.String(),
		UserId:                nullUUIDString(staff.LinkedUserID),
		LinkedUserId:          nullUUIDString(staff.LinkedUserID),
		Email:                 staff.Email,
		DisplayName:           staff.DisplayName,
		Role:                  service.KeyToAdminRole(staff.RoleKey),
		Status:                service.StatusToProto(staff.Status),
		Permissions:           permissionsForRole(staff.RoleKey),
		MfaRequired:           staff.MFARequired,
		CreatedAt:             staff.CreatedAt.Unix(),
		UpdatedAt:             staff.UpdatedAt.Unix(),
		LastAdminLoginAt:      nullTimeUnix(staff.LastAdminLoginAt),
		PasswordResetRequired: staff.PasswordResetRequired,
		LockedUntil:           nullTimeUnix(staff.LockedUntil),
	}
}

func sessionToProto(session *models.Session) *adminv1.AdminSession {
	if session == nil {
		return nil
	}
	return &adminv1.AdminSession{
		Id:            session.ID.String(),
		StaffMemberId: session.StaffMemberID.String(),
		MfaMethod:     session.MFAMethod,
		ExpiresAt:     session.ExpiresAt.Unix(),
	}
}

func nullUUIDString(id uuid.NullUUID) string {
	if id.Valid && id.UUID != uuid.Nil {
		return id.UUID.String()
	}
	return ""
}

func nullTimeUnix(t sql.NullTime) int64 {
	if t.Valid {
		return t.Time.Unix()
	}
	return 0
}

func permissionsForRole(role string) []string {
	switch role {
	case models.RoleOwner:
		return []string{"*"}
	case models.RoleSuperAdmin:
		return []string{"staff.manage", "users.manage", "content.manage", "services.manage", "verification.manage", "metrics.view"}
	case models.RoleAdmin:
		return []string{"users.manage", "content.manage", "services.manage", "verification.manage", "metrics.view"}
	case models.RoleModerator:
		return []string{"content.manage", "users.view", "metrics.view"}
	case models.RoleVerificationReviewer:
		return []string{"verification.manage", "users.view"}
	case models.RoleSupport:
		return []string{"users.view", "verification.view", "services.view"}
	case models.RoleAnalyst:
		return []string{"metrics.view", "users.view", "content.view", "services.view"}
	default:
		return nil
	}
}

func mutationParts(reason *adminv1.AdminMutationReason) (string, string, string) {
	if reason == nil {
		return "", "", ""
	}
	return strings.TrimSpace(reason.GetReasonCode()), strings.TrimSpace(reason.GetReason()), strings.TrimSpace(reason.GetRequestId())
}

func parseUUID(value, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil {
		return uuid.Nil, connectErrorInvalid(field + " must be a valid UUID")
	}
	return id, nil
}

func clientIP(header http.Header) string {
	if ip := strings.TrimSpace(header.Get("X-Client-IP")); ip != "" {
		return ip
	}
	return ""
}

func roleFilter(role userv1.UserRole) *userv1.UserRole {
	if role == userv1.UserRole_USER_ROLE_UNSPECIFIED {
		return nil
	}
	value := role
	return &value
}
