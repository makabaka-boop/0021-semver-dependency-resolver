// Package resolver builds dependency graphs and backtracks to a resolution.
package resolver

import (
	"sort"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/semver"
)

// PackageInfo captures a package and its available versions for resolution.
type PackageInfo struct {
	ID      int64
	Name    string
	Version []VersionInfo
}

// VersionInfo is one version with its dependencies (by package name).
type VersionInfo struct {
	Version      semver.Version
	Dependencies []Dep
}

// Dep is a dependency edge to another package with a constraint.
type Dep struct {
	Package    string
	Constraint semver.Constraint
}

// Resolver holds the in-memory dependency graph for resolution runs.
type Resolver struct {
	ByName    map[string]*PackageInfo
	overrides OverrideSet
	selected  map[string]semver.Version
}

// New builds a Resolver from repository data.
func New(pkgs []domain.Package, versions []domain.PackageVersion, deps map[int64][]domain.DependencyDeclaration) *Resolver {
	r := &Resolver{
		ByName:    map[string]*PackageInfo{},
		overrides: OverrideSet{},
		selected:  map[string]semver.Version{},
	}
	byID := map[int64]*PackageInfo{}
	for _, p := range pkgs {
		pi := &PackageInfo{ID: p.ID, Name: p.Name}
		byID[p.ID] = pi
		r.ByName[p.Name] = pi
	}
	for _, v := range versions {
		pi, ok := byID[v.PackageID]
		if !ok {
			continue
		}
		sv, err := semver.Parse(v.Version)
		if err != nil {
			continue
		}
		vi := VersionInfo{Version: sv}
		for _, d := range deps[v.ID] {
			c, err := semver.ParseConstraint(d.Constraint)
			if err != nil {
				continue
			}
			vi.Dependencies = append(vi.Dependencies, Dep{Package: d.DepPackageName, Constraint: c})
		}
		pi.Version = append(pi.Version, vi)
	}
	for _, pi := range r.ByName {
		sort.Slice(pi.Version, func(i, j int) bool {
			return semver.Less(pi.Version[i].Version, pi.Version[j].Version)
		})
	}
	return r
}

// Result is a successful resolution.
type Result struct {
	Resolved    map[string]string
	Diagnostics []Diagnostic
	// Sources maps package -> source (direct/transitive/override).
	Sources map[string]string
}

// Resolve solves the direct dependencies into a concrete version set.
func (r *Resolver) Resolve(direct []domain.ManifestDependency) (*Result, *domain.Error) {
	s := &solver{
		r:        r,
		selected: r.selected,
		onPath:   map[string]bool{},
		direct:   map[string]bool{},
		diag:     []Diagnostic{},
	}
	for _, d := range direct {
		s.direct[d.Package] = true
	}
	for _, d := range direct {
		c, err := semver.ParseConstraint(d.Constraint)
		if err != nil {
			return nil, domain.NewError(domain.ErrInvalidConstraint, "invalid constraint for "+d.Package, nil)
		}
		if err := s.pick(d.Package, c); err != nil {
			return &Result{Resolved: nil, Diagnostics: s.diag, Sources: nil}, err
		}
	}
	out := make(map[string]string, len(r.selected))
	sources := make(map[string]string, len(r.selected))
	for k, v := range r.selected {
		out[k] = v.Raw
		sources[k] = sourceFor(s, k)
	}
	return &Result{Resolved: out, Diagnostics: s.diag, Sources: sources}, nil
}

// sourceFor classifies a selected package as direct, override or transitive.
func sourceFor(s *solver, name string) string {
	if s.direct[name] {
		return SourceDirect
	}
	if _, ok := s.r.overrides[name]; ok {
		return SourceOverride
	}
	return SourceTransitive
}

type solver struct {
	r        *Resolver
	selected map[string]semver.Version
	onPath   map[string]bool
	direct   map[string]bool
	diag     []Diagnostic
}

// pick selects a version of name satisfying cons, recursing into dependencies.
func (s *solver) pick(name string, cons semver.Constraint) *domain.Error {
	if s.onPath[name] {
		path := []string{}
		for p := range s.onPath {
			path = append(path, p)
		}
		sort.Strings(path)
		s.diag = append(s.diag, circularDiagnostic(name, path))
		return domain.NewError(domain.ErrCircularDependency, "circular dependency involving "+name, nil)
	}
	if v, ok := s.selected[name]; ok {
		if cons.Matches(v) {
			return nil
		}
		s.diag = append(s.diag, conflictBetweenDiagnostic(name, v.Raw, cons.String()))
		return domain.NewError(domain.ErrConflictUnresolvable,
			"conflict on "+name+": already "+v.Raw+" but constraint is "+cons.String(), nil)
	}
	// Apply an override if this package is pinned.
	if _, ok := s.pinnedVersion(name); ok {
		return s.applyOverride(name, cons, &s.diag)
	}
	pi, ok := s.r.ByName[name]
	if !ok {
		s.diag = append(s.diag, missingDiagnostic(name))
		return domain.NewError(domain.ErrVersionMissing, "package not found: "+name, nil)
	}
	var cands []VersionInfo
	for _, v := range pi.Version {
		if cons.Matches(v.Version) {
			cands = append(cands, v)
		}
	}
	if len(cands) == 0 {
		avail := make([]string, len(pi.Version))
		for i, v := range pi.Version {
			avail[i] = v.Version.Raw
		}
		s.diag = append(s.diag, conflictDiagnostic(name, cons.String(), avail))
		return domain.NewError(domain.ErrRangeUnsatisfiable, "no version of "+name+" satisfies "+cons.String(), nil)
	}

	s.onPath[name] = true
	// Prefer higher versions first to satisfy broader downstream ranges with fewest conflicts.
	for i := len(cands) - 1; i >= 0; i-- {
		v := cands[i]
		s.selected[name] = v.Version
		ok := true
		for _, dep := range v.Dependencies {
			if err := s.pick(dep.Package, dep.Constraint); err != nil {
				if err.Code == domain.ErrConflictUnresolvable {
					ok = false
					break
				}
				delete(s.onPath, name)
				delete(s.selected, name)
				return err
			}
		}
		if ok {
			delete(s.onPath, name)
			return nil
		}
		delete(s.selected, name)
	}
	delete(s.onPath, name)
	return domain.NewError(domain.ErrConflictUnresolvable, "cannot satisfy "+name+" constraints from available versions", nil)
}
