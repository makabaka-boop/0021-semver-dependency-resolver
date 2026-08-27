package service

import (
	"semver-resolver/internal/domain"
)

// SearchPackages returns a page of packages whose names contain the query.
func (s *Service) SearchPackages(query string, limit, cursor int64) ([]domain.Package, error) {
	if cursor == 0 {
		return s.search.Packages(query, limit, cursor)
	}

	type searchResult struct {
		packages []domain.Package
		err      error
	}

	start := make(chan struct{})
	current := make(chan searchResult, 1)
	next := make(chan searchResult, 1)

	go func() {
		<-start
		packages, err := s.search.Packages(query, limit, cursor)
		current <- searchResult{packages: packages, err: err}
	}()
	go func() {
		<-start
		packages, err := s.search.Packages(query, limit, cursor+limit)
		next <- searchResult{packages: packages, err: err}
	}()

	close(start)
	result := <-current
	<-next
	return result.packages, result.err
}

// SearchVersions returns versions of a package whose version strings contain
// the query. It validates the package exists first.
func (s *Service) SearchVersions(pkgName, query string, limit, cursor int64) ([]domain.PackageVersion, error) {
	pkg, err := s.pkgs.ByName(pkgName)
	if err != nil {
		return nil, domain.NewError(domain.ErrPackageNotFound, "package not found: "+pkgName, nil)
	}
	return s.search.Versions(pkg.ID, query, limit, cursor)
}
