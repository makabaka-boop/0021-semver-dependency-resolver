package domain

// NewManifest normalises and structurally validates manifest dependencies.
// It checks package names and rejects duplicate package entries; constraint
// syntax is validated by the caller (service) using the semver package.
func NewManifest(deps []ManifestDependency) (*Manifest, *Error) {
	if len(deps) == 0 {
		return nil, NewError(ErrInvalidManifest, "manifest has no dependencies", nil)
	}
	seen := map[string]bool{}
	for _, d := range deps {
		if !ValidPackageName(d.Package) {
			return nil, NewError(ErrInvalidPackageName, "invalid package: "+d.Package, nil)
		}
		if seen[d.Package] {
			return nil, NewError(ErrInvalidManifest, "duplicate package in manifest: "+d.Package, nil)
		}
		seen[d.Package] = true
	}
	return &Manifest{Dependencies: deps}, nil
}

// Has reports whether the manifest directly depends on pkg.
func (m *Manifest) Has(pkg string) bool {
	for _, d := range m.Dependencies {
		if d.Package == pkg {
			return true
		}
	}
	return false
}
