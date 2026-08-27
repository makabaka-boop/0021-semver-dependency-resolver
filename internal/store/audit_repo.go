package store

import (
	"context"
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
	q, args := auditListQuery(f)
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

// Stream returns matching change-log entries as they are read. The producer
// closes both channels after the query has completed.
func (r *AuditRepo) Stream(ctx context.Context, f AuditFilter) (chan domain.ChangeLog, chan error) {
	records := make(chan domain.ChangeLog)
	errs := make(chan error, 1)
	go func() {
		defer close(records)
		defer close(errs)

		q, args := auditListQuery(f)
		rows, err := r.db.QueryContext(ctx, q, args...)
		if err != nil {
			errs <- err
			return
		}
		defer rows.Close()

		for rows.Next() {
			var c domain.ChangeLog
			var created string
			if err := rows.Scan(&c.ID, &c.EntityType, &c.EntityID, &c.Action,
				&c.BeforeJSON, &c.AfterJSON, &created); err != nil {
				errs <- err
				return
			}
			c.CreatedAt = domain.ParseTime(created)
			select {
			case records <- c:
			case <-ctx.Done():
				errs <- ctx.Err()
				return
			}
		}
		if err := rows.Err(); err != nil {
			errs <- err
		}
	}()
	return records, errs
}

func auditListQuery(f AuditFilter) (string, []any) {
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
	return q, args
}
