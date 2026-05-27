package service

import (
	"context"
	"net/http"
	"strings"

	"git.xsenth.com/neosenth/vihi-admin-service/internal/models"
	"git.xsenth.com/neosenth/vihi-admin-service/internal/repository"
	"github.com/google/uuid"
)

type AuditRecord struct {
	RequestID  string
	Action     string
	TargetType string
	TargetID   string
	ReasonCode string
	Reason     string
	Before     any
	After      any
	Metadata   any
}

func (s *Service) RecordAudit(ctx context.Context, auth *AuthenticatedSession, header http.Header, record AuditRecord) error {
	if auth == nil || auth.Staff == nil {
		return ErrUnauthenticated
	}
	log := auditLogForStaff(auth.Staff, record)
	log.IPAddress = repository.NewNullIP(s.ClientIPFromHeaders(header))
	log.UserAgent = strings.TrimSpace(header.Get("User-Agent"))
	return s.repo.CreateAuditLog(ctx, log)
}

func (s *Service) recordAuditForStaffActor(ctx context.Context, actor *models.StaffMember, record AuditRecord) error {
	if actor == nil {
		return ErrUnauthenticated
	}
	return s.repo.CreateAuditLog(ctx, auditLogForStaff(actor, record))
}

func auditLogForStaff(actor *models.StaffMember, record AuditRecord) *models.AuditLog {
	return &models.AuditLog{
		RequestID:    strings.TrimSpace(record.RequestID),
		ActorUserID:  uuid.NullUUID{},
		ActorStaffID: repository.NewNullUUID(actor.ID),
		ActorRoleKey: actor.RoleKey,
		Action:       strings.TrimSpace(record.Action),
		TargetType:   strings.TrimSpace(record.TargetType),
		TargetID:     strings.TrimSpace(record.TargetID),
		ReasonCode:   strings.TrimSpace(record.ReasonCode),
		Reason:       strings.TrimSpace(record.Reason),
		BeforeJSON:   auditJSON(record.Before),
		AfterJSON:    auditJSON(record.After),
		Metadata:     auditJSON(record.Metadata),
	}
}

func auditJSON(value any) string {
	if value == nil {
		return "{}"
	}
	return repository.JSON(value)
}

func StaffAuditSnapshot(staff *models.StaffMember) map[string]any {
	if staff == nil {
		return nil
	}
	out := map[string]any{
		"staff_member_id":         staff.ID.String(),
		"linked_user_id":          nullUUIDAuditValue(staff.LinkedUserID),
		"role_key":                staff.RoleKey,
		"status":                  staff.Status,
		"mfa_required":            staff.MFARequired,
		"password_reset_required": staff.PasswordResetRequired,
	}
	if staff.CreatedBy.Valid && staff.CreatedBy.UUID != uuid.Nil {
		out["created_by"] = staff.CreatedBy.UUID.String()
	}
	return out
}

func nullUUIDAuditValue(id uuid.NullUUID) string {
	if id.Valid && id.UUID != uuid.Nil {
		return id.UUID.String()
	}
	return ""
}
