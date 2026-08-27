package resolver

import (
	"semver-resolver/internal/domain"
	"semver-resolver/internal/semver"
)

// OverrideSet holds package->version pins applied during resolution.
type OverrideSet map[string]string

// NewOverrideSet builds an OverrideSet from the overrides loaded by the store.
func NewOverrideSet(pins map[string]string) OverrideSet {
	if pins == nil {
		return OverrideSet{}
	}
	return OverrideSet(pins)
}

// Apply attaches overrides to a resolver. Overrides are consulted first in
// pick: if the package is pinned, only that version is considered.
func (r *Resolver) Apply(overrides OverrideSet) {
	r.overrides = overrides
}

// withOverride returns the pinned version for name, if any, and whether it is
// overridden. The returned value is raw so callers can compare strings.
func (s *solver) pinnedVersion(name string) (string, bool) {
	v, ok := s.r.overrides[name]
	return v, ok
}

// applyOverride resolves the version for name given an override. It returns an
// error if the pinned version is not registered or does not satisfy cons.
func (s *solver) applyOverride(name string, cons semver.Constraint, diag *[]Diagnostic) *domain.Error {
	pinned, _ := s.pinnedVersion(name)
	pi := s.r.ByName[name]
	if pi == nil {
		if diag != nil {
			*diag = append(*diag, missingDiagnostic(name))
		}
		return domain.NewError(domain.ErrVersionMissing, "override package not found: "+name, nil)
	}
	for _, v := range pi.Version {
		if v.Version.Raw == pinned {
			if !cons.Matches(v.Version) {
				if diag != nil {
					*diag = append(*diag, overrideConflictDiagnostic(name, pinned, cons.String()))
				}
				return domain.NewError(domain.ErrConflictUnresolvable,
					"override pins "+name+" to "+pinned+" which does not satisfy "+cons.String(), nil)
			}
			s.selected[name] = v.Version
			return nil
		}
	}
	if diag != nil {
		*diag = append(*diag, Diagnostic{
			Package:    name,
			Reason:     "override pins " + name + " to " + pinned + " which is not a registered version",
			Suggestion: "register version " + pinned + " of " + name + " or remove the override",
		})
	}
	return domain.NewError(domain.ErrVersionMissing, "override version "+pinned+" of "+name+" is not registered", nil)
}
