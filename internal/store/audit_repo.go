package store

import (
	"strings"

	"semver-resolver/internal/domain"
)

// AuditRepo reads change-log entries for the audit query API.
type AuditRepo struct {
	db *DB
}

// NewAuditRepo builds an AuditRepo.
func NewAuditRepo(db *DB) *AuditRepo { return &AuditRepo{db: db} }

// AuditFilter narrows the audit query.
type AuditFilter struct {
	EntityType string
	EntityID   int64
	Action     string
	Limit      int64
	Cursor     int64
}

// List returns a page of change-log entries matching the filter (stable id
// ordering for cursor paging).
func (r *AuditRepo) List(f AuditFilter) ([]domain.ChangeLog, error) {
	var where []string
	args := []any{f.Cursor} // binds "id > ?"
	if f.EntityType != "" {
		where = append(where, "entity_type = ?")
		args = append(args, f.EntityType)
	}
	if f.EntityID > 0 {
		where = append(where, "entity_id = ?")
		args = append(args, f.EntityID)
	}
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}
	q := `SELECT id, entity_type, entity_id, action, before_json, after_json, created_at FROM change_logs`
	conds := append([]string{"id > ?"}, where...)
	q += " WHERE " + strings.Join(conds, " AND ") + " ORDER BY id LIMIT ?"
	args = append(args, f.Limit)
	rows, err := r.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.ChangeLog
	for rows.Next() {
		var c domain.ChangeLog
		var created string
		if err := rows.Scan(&c.ID, &c.EntityType, &c.EntityID, &c.Action,
			&c.BeforeJSON, &c.AfterJSON, &created); err != nil {
			return nil, err
		}
		c.CreatedAt = domain.ParseTime(created)
		out = append(out, c)
	}
	return out, rows.Err()
}
