package service

import (
	"database/sql"
	"errors"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/semver"
)

// RegisterOverride pins a package to a specific version for resolution.
// The pin is validated (package registered, semver valid, version exists) and
// an audit entry records the change within the same transaction.
func (s *Service) RegisterOverride(pkgName, version string) (domain.Override, bool, error) {
	if !domain.ValidPackageName(pkgName) {
		return domain.Override{}, false, domain.NewError(domain.ErrInvalidPackageName, "invalid package name: "+pkgName, nil)
	}
	if _, err := semver.Parse(version); err != nil {
		return domain.Override{}, false, err
	}
	pkg, err := s.pkgs.ByName(pkgName)
	if err != nil {
		return domain.Override{}, false, domain.NewError(domain.ErrPackageNotFound, "package not found: "+pkgName, nil)
	}
	// The pinned version must actually be registered.
	v := s.versions.ByPackageAndVersion(pkg.ID, version)
	if v.ID == 0 {
		return domain.Override{}, false, domain.NewError(domain.ErrVersionMissing,
			"version "+version+" of "+pkgName+" is not registered", nil)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return domain.Override{}, false, err
	}
	defer tx.Rollback()

	before, _ := s.overrides.ByPackage(pkgName)
	beforeJSON := "{}"
	if before.ID != 0 {
		beforeJSON = domain.EncodeJSON(before)
	}

	res, err := tx.Exec(
		`INSERT INTO overrides(package_name, version, created_at) VALUES(?,?,?)
		 ON CONFLICT(package_name) DO UPDATE SET version=excluded.version, created_at=excluded.created_at`,
		pkgName, version, domain.NowISO())
	if err != nil {
		return domain.Override{}, false, err
	}
	id, _ := res.LastInsertId()

	after := domain.Override{ID: id, PackageName: pkgName, Version: version}
	_, _ = tx.Exec(
		`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES(?,?,?,?,?,datetime('now'))`,
		"override", id, "upsert", beforeJSON, domain.EncodeJSON(after))

	if err := tx.Commit(); err != nil {
		return domain.Override{}, false, err
	}
	created := before.ID == 0
	if created {
		s.clearAuditCache()
	}
	o, err := s.overrides.ByPackage(pkgName)
	return o, created, err
}

// RemoveOverride deletes an override by package name, writing an audit entry.
func (s *Service) RemoveOverride(pkgName string) error {
	before, err := s.overrides.ByPackage(pkgName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.NewError(domain.ErrPackageNotFound, "override not found for: "+pkgName, nil)
		}
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM overrides WHERE package_name = ?`, pkgName); err != nil {
		return err
	}
	_, _ = tx.Exec(
		`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES(?,?,?,?,?,datetime('now'))`,
		"override", before.ID, "delete", domain.EncodeJSON(before), "{}")
	return tx.Commit()
}

// ListOverrides returns all overrides in package-name order.
func (s *Service) ListOverrides() ([]domain.Override, error) {
	return s.overrides.List()
}
