// Package service implements application services with transaction boundaries.
package service

import (
	"semver-resolver/internal/audit"
	"semver-resolver/internal/domain"
	"semver-resolver/internal/store"
)

// Service wires repositories, resolver and audit logger.
type Service struct {
	db        *store.DB
	pkgs      *store.PackageRepo
	versions  *store.VersionRepo
	deps      *store.DependencyRepo
	resols    *store.ResolutionRepo
	overrides *store.OverrideRepo
	auditRepo *store.AuditRepo
	search    *store.SearchRepo
	audit     *audit.Log
}

// New builds a Service.
func New(db *store.DB) *Service {
	return &Service{
		db:        db,
		pkgs:      store.NewPackageRepo(db),
		versions:  store.NewVersionRepo(db),
		deps:      store.NewDependencyRepo(db),
		resols:    store.NewResolutionRepo(db),
		overrides: store.NewOverrideRepo(db),
		auditRepo: store.NewAuditRepo(db),
		search:    store.NewSearchRepo(db),
		audit:     audit.New(db),
	}
}

// ResolveInput is the resolve request.
type ResolveInput struct {
	Dependencies []domain.ManifestDependency
}

// ResolveResult is the outcome of a resolution.
type ResolveResult struct {
	ResolutionID int64             `json:"resolution_id"`
	Status       string            `json:"status"`
	Resolved     map[string]string `json:"resolved"`
	Conflicts    []string          `json:"conflicts"`
	Diagnostics  []Diagnostic      `json:"diagnostics,omitempty"`
	Suggestions  []string          `json:"suggestions,omitempty"`
	ErrorCode    string            `json:"error_code,omitempty"`
	ErrorMessage string            `json:"error_message,omitempty"`
}

// Diagnostic surfaces a conflict explanation and a concrete fix suggestion.
type Diagnostic struct {
	Package    string `json:"package"`
	Constraint string `json:"constraint,omitempty"`
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}
