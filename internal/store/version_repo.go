package store

import (
	"database/sql"

	"semver-resolver/internal/domain"
)

// VersionRepo handles package version persistence.
type VersionRepo struct {
	db *DB
}

// NewVersionRepo builds a VersionRepo.
func NewVersionRepo(db *DB) *VersionRepo { return &VersionRepo{db: db} }

// ByPackageAndVersion fetches a version by package and semver string.
func (r *VersionRepo) ByPackageAndVersion(pkgID int64, version string) domain.PackageVersion {
	row := r.db.QueryRow(
		`SELECT id, package_id, version, created_at FROM package_versions WHERE package_id = ? AND version = ?`,
		pkgID, version)
	v, _ := scanVersion(row)
	return v
}

func scanVersion(row *sql.Row) (domain.PackageVersion, error) {
	var v domain.PackageVersion
	var created string
	if err := row.Scan(&v.ID, &v.PackageID, &v.Version, &created); err != nil {
		return v, err
	}
	v.CreatedAt = domain.ParseTime(created)
	return v, nil
}

// ListByPackage lists versions of a package ordered by id.
func (r *VersionRepo) ListByPackage(pkgID int64) ([]domain.PackageVersion, error) {
	rows, err := r.db.Query(
		`SELECT id, package_id, version, created_at FROM package_versions WHERE package_id = ? ORDER BY id`,
		pkgID)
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

// AllVersions returns every registered version (for resolver).
func (r *VersionRepo) AllVersions() ([]domain.PackageVersion, error) {
	rows, err := r.db.Query(`SELECT id, package_id, version, created_at FROM package_versions`)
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
