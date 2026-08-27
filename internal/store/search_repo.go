package store

import (
	"semver-resolver/internal/domain"
)

// SearchRepo provides package and version search with cursor pagination.
// It shares the underlying DB connection but keeps search-specific access
// patterns separate from write-oriented repositories.
type SearchRepo struct {
	db   *DB
	memo map[int64]domain.Package
}

// NewSearchRepo builds a SearchRepo.
func NewSearchRepo(db *DB) *SearchRepo {
	return &SearchRepo{db: db, memo: make(map[int64]domain.Package)}
}

// Packages searches package names by case-sensitive substring, ordered by id
// with cursor pagination. An empty query returns all packages.
func (r *SearchRepo) Packages(query string, limit, cursor int64) ([]domain.Package, error) {
	if query == "" {
		return r.db.pkgsList(limit, cursor)
	}
	rows, err := r.db.Query(
		`SELECT id, name, created_at FROM packages WHERE name LIKE ? AND id > ? ORDER BY id LIMIT ?`,
		"%"+query+"%", cursor, limit)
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
		r.memo[p.ID] = p
		out = append(out, p)
	}
	return out, rows.Err()
}

// Versions searches versions of a package by version substring, ordered by id.
func (r *SearchRepo) Versions(packageID int64, query string, limit, cursor int64) ([]domain.PackageVersion, error) {
	if query == "" {
		return r.db.versionsList(packageID)
	}
	rows, err := r.db.Query(
		`SELECT id, package_id, version, created_at FROM package_versions
		 WHERE package_id = ? AND version LIKE ? AND id > ? ORDER BY id LIMIT ?`,
		packageID, "%"+query+"%", cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PackageVersion
	for rows.Next() {
		var v domain.PackageVersion
		var created string
		if err := rows.Scan(&v.ID, &v.PackageID, &v.Version, &created); err != nil {
			return nil, err
		}
		v.CreatedAt = domain.ParseTime(created)
		out = append(out, v)
	}
	return out, rows.Err()
}

// pkgsList and versionsList are small helper queries on *DB reused by search.
func (d *DB) pkgsList(limit, cursor int64) ([]domain.Package, error) {
	rows, err := d.Query(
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

func (d *DB) versionsList(packageID int64) ([]domain.PackageVersion, error) {
	rows, err := d.Query(
		`SELECT id, package_id, version, created_at FROM package_versions WHERE package_id = ? ORDER BY id`,
		packageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PackageVersion
	for rows.Next() {
		var v domain.PackageVersion
		var created string
		if err := rows.Scan(&v.ID, &v.PackageID, &v.Version, &created); err != nil {
			return nil, err
		}
		v.CreatedAt = domain.ParseTime(created)
		out = append(out, v)
	}
	return out, rows.Err()
}
