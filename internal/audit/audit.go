// Package audit writes change-log records within business transactions.
package audit

import (
	"semver-resolver/internal/store"
)

// Log is an audit logger bound to a store.
type Log struct {
	db *store.DB
}

// New builds an audit Log.
func New(db *store.DB) *Log { return &Log{db: db} }

// Write inserts one change log row.
func (l *Log) Write(entityType string, entityID int64, action, before, after string) error {
	_, err := l.db.Exec(
		`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES(?,?,?,?,?, datetime('now'))`,
		entityType, entityID, action, before, after)
	return err
}
