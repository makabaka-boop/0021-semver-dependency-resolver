package store

import (
	"database/sql"

	"semver-resolver/internal/domain"
)

// PackageRepo handles package persistence.
type PackageRepo struct {
	db *DB
}

// NewPackageRepo builds a PackageRepo.
func NewPackageRepo(db *DB) *PackageRepo { return &PackageRepo{db: db} }

// Create inserts a package, returning the Package. Idempotent by name.
func (r *PackageRepo) Create(name string) (domain.Package, bool, error) {
	now := domain.NowISO()
	var p domain.Package
	res, err := r.db.Exec(`INSERT OR IGNORE INTO packages(name, created_at) VALUES(?,?)`, name, now)
	if err != nil {
		return p, false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		id, _ := res.LastInsertId()
		p, err := r.getByID(id)
		return p, true, err
	}
	p, err = r.ByName(name)
	return p, false, err
}

// ByName fetches a package by name.
func (r *PackageRepo) ByName(name string) (domain.Package, error) {
	row := r.db.QueryRow(`SELECT id, name, created_at FROM packages WHERE name = ?`, name)
	return scanPackage(row)
}

func (r *PackageRepo) getByID(id int64) (domain.Package, error) {
	row := r.db.QueryRow(`SELECT id, name, created_at FROM packages WHERE id = ?`, id)
	return scanPackage(row)
}

func scanPackage(row *sql.Row) (domain.Package, error) {
	var p domain.Package
	var created string
	if err := row.Scan(&p.ID, &p.Name, &created); err != nil {
		return p, err
	}
	p.CreatedAt = domain.ParseTime(created)
	return p, nil
}

// List returns a page of packages ordered by id.
func (r *PackageRepo) List(limit, cursor int64) ([]domain.Package, error) {
	reader, err := r.db.packageListReader()
	if err != nil {
		return nil, err
	}
	rows, err := reader.Query(
		`SELECT id, name, created_at FROM packages WHERE id > ? ORDER BY id LIMIT ?`,
		cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Package
	for rows.Next() {
		var p domain.Package
		var created string
		if err := rows.Scan(&p.ID, &p.Name, &created); err != nil {
			return nil, err
		}
		p.CreatedAt = domain.ParseTime(created)
		out = append(out, p)
	}
	return out, rows.Err()
}
