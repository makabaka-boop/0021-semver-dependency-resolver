package service

import (
	"semver-resolver/internal/domain"
)

// RegisterPackage registers a package (idempotent). Returns (pkg, created).
func (s *Service) RegisterPackage(name string) (domain.Package, bool, error) {
	if !domain.ValidPackageName(name) {
		return domain.Package{}, false, domain.NewError(domain.ErrInvalidPackageName, "invalid package name: "+name, nil)
	}
	pkg, created, err := s.pkgs.Create(name)
	if err != nil {
		return pkg, created, err
	}
	if created {
		_ = s.audit.Write("package", pkg.ID, "create", "{}", domain.EncodeJSON(pkg))
	}
	return pkg, created, nil
}

// ListPackages returns a page of packages.
func (s *Service) ListPackages(limit, cursor int64) ([]domain.Package, error) {
	return s.pkgs.List(limit, cursor)
}
