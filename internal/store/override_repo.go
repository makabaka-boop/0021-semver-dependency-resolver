package store

import (
	"database/sql"

	"semver-resolver/internal/domain"
)

// OverrideRepo persists dependency overrides.
type OverrideRepo struct {
	db *DB
}

// NewOverrideRepo builds an OverrideRepo.
func NewOverrideRepo(db *DB) *OverrideRepo { return &OverrideRepo{db: db} }

// ByPackage fetches an override by package name.
func (r *OverrideRepo) ByPackage(name string) (domain.Override, error) {
	row := r.db.QueryRow(
		`SELECT id, package_name, version, created_at FROM overrides WHERE package_name = ?`, name)
	return scanOverride(row)
}

// List returns all overrides ordered by package name.
func (r *OverrideRepo) List() ([]domain.Override, error) {
	rows, err := r.db.Query(
		`SELECT id, package_name, version, created_at FROM overrides ORDER BY package_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Override
	for rows.Next() {
		o, err := scanOverrideRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func scanOverride(row *sql.Row) (domain.Override, error) {
	var o domain.Override
	var created string
	if err := row.Scan(&o.ID, &o.PackageName, &o.Version, &created); err != nil {
		return o, err
	}
	o.CreatedAt = domain.ParseTime(created)
	return o, nil
}

func scanOverrideRows(rows *sql.Rows) (domain.Override, error) {
	var o domain.Override
	var created string
	if err := rows.Scan(&o.ID, &o.PackageName, &o.Version, &created); err != nil {
		return o, err
	}
	o.CreatedAt = domain.ParseTime(created)
	return o, nil
}
