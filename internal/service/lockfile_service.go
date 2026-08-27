package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"semver-resolver/internal/domain"
)

// LockfileService generates and exports lock artifacts for successful
// resolutions.
type LockfileService struct {
	s *Service
}

// NewLockfileService builds a LockfileService.
func NewLockfileService(s *Service) *LockfileService { return &LockfileService{s: s} }

// Generate builds a domain.Lockfile for a successful resolution record. It
// recomputes each package's dependency edges from the stored declaration data
// so the lock file is self-contained. It fails for failed/absent resolutions.
func (l *LockfileService) Generate(resolutionID int64) (domain.Lockfile, error) {
	rec, err := l.s.Resolution(resolutionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Lockfile{}, domain.NewError(domain.ErrPackageNotFound, "resolution not found", nil)
		}
		return domain.Lockfile{}, err
	}
	if rec.Status != "success" {
		return domain.Lockfile{}, domain.NewError(domain.ErrConflictUnresolvable,
			"cannot lockfile a "+rec.Status+" resolution (id="+intStr(rec.ID)+")", nil)
	}

	resolved := map[string]string{}
	if err := json.Unmarshal([]byte(rec.ResolvedJSON), &resolved); err != nil || len(resolved) == 0 {
		return domain.Lockfile{}, domain.NewError(domain.ErrConflictUnresolvable, "resolution has no resolved versions", nil)
	}

	lf := domain.Lockfile{
		LockfileVersion: domain.LockfileVersion,
		ResolutionID:    rec.ID,
		GeneratedAt:     domain.NowISO(),
		Resolved:        resolved,
		Dependencies:    map[string][]domain.LockDep{},
	}

	// Populate dependency edges per resolved package from registered versions.
	for pkg, ver := range resolved {
		pkgID, err := l.s.packageID(pkg)
		if err != nil {
			continue
		}
		v := l.s.versions.ByPackageAndVersion(pkgID, ver)
		if v.ID == 0 {
			continue
		}
		deps := l.s.deps.ForVersion(v.ID)
		for _, d := range deps {
			lf.Dependencies[pkg] = append(lf.Dependencies[pkg], domain.LockDep{
				Package:    d.DepPackageName,
				Constraint: d.Constraint,
			})
		}
	}
	return lf, nil
}

// packageID resolves a package name to its numeric id (0 if absent).
func (s *Service) packageID(name string) (int64, error) {
	pkg, err := s.pkgs.ByName(name)
	if err != nil {
		return 0, err
	}
	return pkg.ID, nil
}

func intStr(n int64) string { return strconv.FormatInt(n, 10) }
