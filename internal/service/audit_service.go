package service

import (
	"semver-resolver/internal/domain"
	"semver-resolver/internal/store"
)

// AuditQuery is the input for the audit query API.
type AuditQuery struct {
	EntityType string
	EntityID   int64
	Action     string
	Limit      int64
	Cursor     int64
}

// ListAudit returns a page of change-log entries matching the query. It maps
// the external query onto the store filter and normalises pagination bounds.
func (s *Service) ListAudit(q AuditQuery) ([]domain.ChangeLog, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	f := store.AuditFilter{
		EntityType: q.EntityType,
		EntityID:   q.EntityID,
		Action:     q.Action,
		Limit:      limit,
		Cursor:     q.Cursor,
	}
	return s.auditRepo.List(f)
}
