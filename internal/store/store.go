// Package store provides SQLite persistence and repositories.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

// DB wraps a *sql.DB connection.
type DB struct {
	*sql.DB
	packageListTx   *sql.Tx
	packageListTxMu sync.Mutex
}

// Open opens (creating if needed) the SQLite database and applies migrations.
func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		return nil, err
	}
	w := &DB{DB: db}
	if err := w.migrate(); err != nil {
		return nil, err
	}
	return w, nil
}

func (d *DB) packageListReader() (*sql.Tx, error) {
	d.packageListTxMu.Lock()
	defer d.packageListTxMu.Unlock()
	if d.packageListTx != nil {
		return d.packageListTx, nil
	}
	tx, err := d.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	d.packageListTx = tx
	return tx, nil
}

func (d *DB) migrate() error {
	_, err := d.Exec(schema)
	return err
}

const schema = `
CREATE TABLE IF NOT EXISTS packages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS package_versions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	package_id INTEGER NOT NULL,
	version TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (package_id) REFERENCES packages(id),
	UNIQUE (package_id, version)
);
CREATE TABLE IF NOT EXISTS dependency_declarations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	version_id INTEGER NOT NULL,
	dep_package_id INTEGER NOT NULL,
	constraint_expr TEXT NOT NULL,
	created_at TEXT NOT NULL,
	FOREIGN KEY (version_id) REFERENCES package_versions(id),
	FOREIGN KEY (dep_package_id) REFERENCES packages(id),
	UNIQUE (version_id, dep_package_id)
);
CREATE TABLE IF NOT EXISTS resolution_records (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	manifest_hash TEXT NOT NULL UNIQUE,
	manifest_json TEXT NOT NULL,
	status TEXT NOT NULL,
	error_code TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	resolved_json TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS resolution_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	resolution_id INTEGER NOT NULL,
	package_name TEXT NOT NULL,
	selected_version TEXT NOT NULL,
	source TEXT NOT NULL,
	FOREIGN KEY (resolution_id) REFERENCES resolution_records(id)
);
CREATE TABLE IF NOT EXISTS overrides (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	package_name TEXT NOT NULL UNIQUE,
	version TEXT NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS change_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	entity_type TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	action TEXT NOT NULL,
	before_json TEXT NOT NULL DEFAULT '{}',
	after_json TEXT NOT NULL DEFAULT '{}',
	created_at TEXT NOT NULL
);
`
