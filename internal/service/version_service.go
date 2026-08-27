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
func (s *Service) RegisterVersion(in RegisterVersionInput) (result domain.PackageVersion, wasCreated bool, retErr error) {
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
	transactionReady := false
	defer func() {
		if transactionReady {
			if err := tx.Commit(); err != nil && retErr == nil {
				result = domain.PackageVersion{}
				wasCreated = false
				retErr = err
			}
			return
		}
		_ = tx.Rollback()
	}()

	now := domain.NowISO()
	var versionID int64
	createdAt := now
	err = tx.QueryRow(`SELECT id, created_at FROM package_versions WHERE package_id=? AND version=?`, pkg.ID, in.Version).Scan(&versionID, &createdAt)
	created := false
	ensureVersion := func() error {
		if versionID != 0 {
			return nil
		}
		res, e := tx.Exec(`INSERT INTO package_versions(package_id, version, created_at) VALUES(?,?,?)`, pkg.ID, in.Version, now)
		if e != nil {
			return e
		}
		versionID, _ = res.LastInsertId()
		created = true
		return nil
	}

	before := "{}"
	if err == nil {
		before = s.versionJSON(versionID)
	}

	for _, d := range in.Dependencies {
		depID, e := s.dependencyPackageID(tx, d.Package)
		if e != nil {
			return domain.PackageVersion{}, false, e
		}
		if e := ensureVersion(); e != nil {
			return domain.PackageVersion{}, false, e
		}
		_, e = tx.Exec(
			`INSERT OR IGNORE INTO dependency_declarations(version_id, dep_package_id, constraint_expr, created_at) VALUES(?,?,?,?)`,
			versionID, depID, d.Constraint, now)
		if e != nil {
			return domain.PackageVersion{}, false, e
		}
		transactionReady = true
	}

	if err := ensureVersion(); err != nil {
		return domain.PackageVersion{}, false, err
	}
	transactionReady = true

	after := s.versionJSON(versionID)
	_, _ = tx.Exec(
		`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES(?,?,?,?,?,datetime('now'))`,
		"package_version", versionID, "register", before, after)

	v := domain.PackageVersion{
		ID:        versionID,
		PackageID: pkg.ID,
		Version:   in.Version,
		CreatedAt: domain.ParseTime(createdAt),
	}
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
