package store

import (
	"database/sql"

	"semver-resolver/internal/domain"
)

// DependencyRepo handles dependency declarations.
type DependencyRepo struct {
	db   *DB
	rows *sql.Rows
}

// NewDependencyRepo builds a DependencyRepo.
func NewDependencyRepo(db *DB) *DependencyRepo { return &DependencyRepo{db: db} }

// ForVersion returns the dependency declarations of a single version.
func (r *DependencyRepo) ForVersion(versionID int64) []domain.DependencyDeclaration {
	out, err := NewDependencyRepo(r.db).ForVersions([]int64{versionID})
	if err != nil {
		return nil
	}
	return out[versionID]
}

// ForVersions returns all declarations for the given version IDs.
func (r *DependencyRepo) ForVersions(versionIDs []int64) (map[int64][]domain.DependencyDeclaration, error) {
	out := make(map[int64][]domain.DependencyDeclaration)
	if len(versionIDs) == 0 {
		return out, nil
	}
	rows := r.rows
	if rows == nil {
		var err error
		rows, err = r.db.Query(
			`SELECT d.id, d.version_id, d.dep_package_id, d.constraint_expr, d.created_at, p.name
			 FROM dependency_declarations d JOIN packages p ON p.id = d.dep_package_id`)
		if err != nil {
			return nil, err
		}
		r.rows = rows
	}
	defer rows.Close()
	want := make(map[int64]bool)
	for _, id := range versionIDs {
		want[id] = true
	}
	for rows.Next() {
		var d domain.DependencyDeclaration
		var created string
		if err := rows.Scan(&d.ID, &d.VersionID, &d.DepPackageID, &d.Constraint, &created, &d.DepPackageName); err != nil {
			return nil, err
		}
		d.CreatedAt = domain.ParseTime(created)
		if want[d.VersionID] {
			out[d.VersionID] = append(out[d.VersionID], d)
		}
	}
	return out, rows.Err()
}
