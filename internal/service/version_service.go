package service

import (
	"encoding/json"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/semver"
)

// RegisterVersionInput carries a version registration request.
type RegisterVersionInput struct {
	PackageName  string
	Version      string
	Dependencies []domain.ManifestDependency
}

// RegisterVersion registers a package version and its dependencies.
func (s *Service) RegisterVersion(in RegisterVersionInput) (domain.PackageVersion, bool, error) {
	if !domain.ValidPackageName(in.PackageName) {
		return domain.PackageVersion{}, false, domain.NewError(domain.ErrInvalidPackageName, "invalid package name: "+in.PackageName, nil)
	}
	if _, err := semver.Parse(in.Version); err != nil {
		return domain.PackageVersion{}, false, err
	}
	for _, d := range in.Dependencies {
		if !domain.ValidPackageName(d.Package) {
			return domain.PackageVersion{}, false, domain.NewError(domain.ErrInvalidPackageName, "invalid dependency package: "+d.Package, nil)
		}
		if _, err := semver.ParseConstraint(d.Constraint); err != nil {
			return domain.PackageVersion{}, false, err
		}
	}
	pkg, err := s.pkgs.ByName(in.PackageName)
	if err != nil {
		return domain.PackageVersion{}, false, domain.NewError(domain.ErrPackageNotFound, "package not found: "+in.PackageName, nil)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return domain.PackageVersion{}, false, err
	}
	defer tx.Rollback()

	for _, d := range in.Dependencies {
		var tmp int64
		if err := tx.QueryRow(`SELECT id FROM packages WHERE name = ?`, d.Package).Scan(&tmp); err != nil {
			return domain.PackageVersion{}, false, domain.NewError(domain.ErrVersionMissing, "dependency package not registered: "+d.Package, nil)
		}
	}

	now := domain.NowISO()
	var versionID int64
	err = tx.QueryRow(`SELECT id FROM package_versions WHERE package_id=? AND version=?`, pkg.ID, in.Version).Scan(&versionID)
	created := false
	if err != nil {
		res, e := tx.Exec(`INSERT INTO package_versions(package_id, version, created_at) VALUES(?,?,?)`, pkg.ID, in.Version, now)
		if e != nil {
			return domain.PackageVersion{}, false, e
		}
		versionID, _ = res.LastInsertId()
		created = true
	}

	before := "{}"
	if !created {
		before = s.versionJSON(versionID)
	}

	for _, d := range in.Dependencies {
		var depID int64
		_ = tx.QueryRow(`SELECT id FROM packages WHERE name = ?`, d.Package).Scan(&depID)
		_, e := tx.Exec(
			`INSERT OR IGNORE INTO dependency_declarations(version_id, dep_package_id, constraint_expr, created_at) VALUES(?,?,?,?)`,
			versionID, depID, d.Constraint, now)
		if e != nil {
			return domain.PackageVersion{}, false, e
		}
	}

	after := s.versionJSON(versionID)
	_, _ = tx.Exec(
		`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES(?,?,?,?,?,datetime('now'))`,
		"package_version", versionID, "register", before, after)

	if err := tx.Commit(); err != nil {
		return domain.PackageVersion{}, false, err
	}

	v := s.versions.ByPackageAndVersion(pkg.ID, in.Version)
	return v, created, nil
}

func (s *Service) versionJSON(versionID int64) string {
	rows, err := s.db.Query(
		`SELECT d.dep_package_id, d.constraint_expr, p.name FROM dependency_declarations d JOIN packages p ON p.id=d.dep_package_id WHERE d.version_id=?`, versionID)
	if err != nil {
		return "{}"
	}
	defer rows.Close()
	var deps []map[string]string
	for rows.Next() {
		var depID int64
		var c, pn string
		if rows.Scan(&depID, &c, &pn) == nil {
			deps = append(deps, map[string]string{"package": pn, "constraint": c})
		}
	}
	b, _ := json.Marshal(deps)
	return string(b)
}

// ListVersions returns versions of a package.
func (s *Service) ListVersions(name string) ([]domain.PackageVersion, error) {
	pkg, err := s.pkgs.ByName(name)
	if err != nil {
		return nil, domain.NewError(domain.ErrPackageNotFound, "package not found: "+name, nil)
	}
	return s.versions.ListByPackage(pkg.ID)
}
