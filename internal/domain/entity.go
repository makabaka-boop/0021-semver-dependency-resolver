package domain

import (
	"encoding/json"
	"regexp"
	"time"
)

// Package is a registered component package.
type Package struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// PackageVersion is a registered version of a package.
type PackageVersion struct {
	ID         int64     `json:"id"`
	PackageID  int64     `json:"package_id"`
	Version    string    `json:"version"`
	CreatedAt  time.Time `json:"created_at"`
	Dependency []DependencyDeclaration
}

// DependencyDeclaration links a package version to its dependency constraint.
type DependencyDeclaration struct {
	ID             int64     `json:"id"`
	VersionID      int64     `json:"version_id"`
	DepPackageID   int64     `json:"dep_package_id"`
	DepPackageName string    `json:"dep_package_name,omitempty"`
	Constraint     string    `json:"constraint"`
	CreatedAt      time.Time `json:"created_at"`
}

// ResolutionRecord stores one manifest resolution attempt.
type ResolutionRecord struct {
	ID           int64     `json:"id"`
	ManifestHash string    `json:"manifest_hash"`
	ManifestJSON string    `json:"manifest_json"`
	Status       string    `json:"status"`
	ErrorCode    string    `json:"error_code,omitempty"`
	ErrorMessage string    `json:"error_message,omitempty"`
	ResolvedJSON string    `json:"resolved_json,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	Items        []ResolutionItem
}

// ResolutionItem is a single resolved package/version pair.
type ResolutionItem struct {
	ID              int64  `json:"id"`
	ResolutionID    int64  `json:"resolution_id"`
	PackageName     string `json:"package_name"`
	SelectedVersion string `json:"selected_version"`
	Source          string `json:"source"`
}

// ChangeLog captures audit of entity mutations.
type ChangeLog struct {
	ID         int64     `json:"id"`
	EntityType string    `json:"entity_type"`
	EntityID   int64     `json:"entity_id"`
	Action     string    `json:"action"`
	BeforeJSON string    `json:"before_json"`
	AfterJSON  string    `json:"after_json"`
	CreatedAt  time.Time `json:"created_at"`
}

// Manifest is the submitted direct dependency set.
type Manifest struct {
	Dependencies []ManifestDependency `json:"dependencies"`
}

// ManifestDependency is one package/constraint pair in a manifest.
type ManifestDependency struct {
	Package    string `json:"package"`
	Constraint string `json:"constraint"`
}

// EncodeJSON serialises v to indented JSON (or "{}" on error, for changelog).
func EncodeJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

var pkgNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,127}$`)

// ValidPackageName reports whether name is a valid package name.
func ValidPackageName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	return pkgNameRe.MatchString(name)
}
