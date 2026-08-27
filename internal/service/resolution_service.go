package service

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/resolver"
	"semver-resolver/internal/semver"
)

// Resolve runs a resolution and persists the record.
func (s *Service) Resolve(in ResolveInput) (*ResolveResult, *domain.Error) {
	manifest, derr := domain.NewManifest(in.Dependencies)
	if derr != nil {
		return nil, derr
	}
	for _, d := range manifest.Dependencies {
		if _, err := semver.ParseConstraint(d.Constraint); err != nil {
			if de, ok := err.(*domain.Error); ok {
				return nil, de
			}
			return nil, domain.NewError(domain.ErrInvalidConstraint, err.Error(), nil)
		}
	}

	manifestJSON := domain.EncodeJSON(*manifest)
	hash := hashManifest(manifestJSON)

	pkgs, err := s.pkgs.List(1<<30, 0)
	if err != nil {
		return nil, domain.NewError(domain.ErrConflictUnresolvable, "storage error", nil)
	}
	vers, err := s.versions.AllVersions()
	if err != nil {
		return nil, domain.NewError(domain.ErrConflictUnresolvable, "storage error", nil)
	}
	var ids []int64
	for _, v := range vers {
		ids = append(ids, v.ID)
	}
	deps, err := s.deps.ForVersions(ids)
	if err != nil {
		return nil, domain.NewError(domain.ErrConflictUnresolvable, "storage error", nil)
	}
	overrides, err := s.overrides.List()
	if err != nil {
		return nil, domain.NewError(domain.ErrConflictUnresolvable, "storage error", nil)
	}
	r := resolver.New(pkgs, vers, deps)
	r.Apply(resolver.NewOverrideSet(domain.NewOverrideList(overrides).Map()))

	rec := domain.ResolutionRecord{
		ManifestHash: hash,
		ManifestJSON: manifestJSON,
		Status:       "resolving",
	}
	rec, err = s.resols.Create(rec)
	if err != nil {
		existing, e2 := s.resols.ByHash(hash)
		if e2 != nil {
			return nil, domain.NewError(domain.ErrConflictUnresolvable, "storage error", nil)
		}
		// Idempotent re-resolve of an identical manifest: reuse the final record.
		if existing.Status == "success" || existing.Status == "failed" {
			return s.resultFromRecord(existing)
		}
		rec = existing
	}

	result, derr := r.Resolve(in.Dependencies)
	resolvedMap := map[string]string{}
	status := "success"
	code := ""
	msg := ""
	conflicts := []string{}
	var diagnostics []Diagnostic
	var suggestions []string

	if derr != nil {
		status = "failed"
		code = string(derr.Code)
		msg = derr.Message
		conflicts = append(conflicts, msg)
		// Surface structured diagnostics from the resolver when available.
		if result != nil {
			for _, d := range result.Diagnostics {
				diagnostics = append(diagnostics, Diagnostic{
					Package:    d.Package,
					Constraint: d.Constraint,
					Reason:     d.Reason,
					Suggestion: d.Suggestion,
				})
				if d.Suggestion != "" {
					suggestions = append(suggestions, d.Suggestion)
				}
			}
		}
	} else {
		resolvedMap = result.Resolved
	}

	resolvedJSON := "{}"
	if len(resolvedMap) > 0 {
		resolvedJSON = domain.EncodeJSON(resolvedMap)
	}
	_ = s.resols.UpdateStatus(rec.ID, status, code, msg, resolvedJSON)

	_ = s.audit.Write("resolution", rec.ID, "resolve",
		rec.ManifestJSON, domain.EncodeJSON(map[string]any{"status": status, "error": msg, "resolved": resolvedMap}))

	if status == "success" {
		src := map[string]string{}
		if result != nil {
			src = result.Sources
		}
		names := make([]string, 0, len(resolvedMap))
		for k := range resolvedMap {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, n := range names {
			source := "transitive"
			if manifest.Has(n) {
				source = "direct"
			}
			if s2, ok := src[n]; ok && s2 != "" {
				source = s2
			}
			_ = s.resols.AddItem(domain.ResolutionItem{
				ResolutionID:    rec.ID,
				PackageName:     n,
				SelectedVersion: resolvedMap[n],
				Source:          source,
			})
		}
	}

	return &ResolveResult{
		ResolutionID: rec.ID,
		Status:       status,
		Resolved:     resolvedMap,
		Conflicts:    conflicts,
		Diagnostics:  diagnostics,
		Suggestions:  suggestions,
		ErrorCode:    code,
		ErrorMessage: msg,
	}, derr
}

// resultFromRecord rebuilds a ResolveResult from a persisted record.
func (s *Service) resultFromRecord(rec domain.ResolutionRecord) (*ResolveResult, *domain.Error) {
	resolved := map[string]string{}
	if rec.ResolvedJSON != "" && rec.ResolvedJSON != "{}" {
		if err := json.Unmarshal([]byte(rec.ResolvedJSON), &resolved); err != nil {
			resolved = map[string]string{}
		}
	}
	var dErr *domain.Error
	if rec.Status == "failed" {
		dErr = domain.NewError(domain.ErrorCode(rec.ErrorCode), rec.ErrorMessage, nil)
	}
	return &ResolveResult{
		ResolutionID: rec.ID,
		Status:       rec.Status,
		Resolved:     resolved,
		Conflicts:    conflictList(rec),
		ErrorCode:    rec.ErrorCode,
		ErrorMessage: rec.ErrorMessage,
	}, dErr
}

func conflictList(rec domain.ResolutionRecord) []string {
	if rec.ErrorMessage == "" {
		return []string{}
	}
	return []string{rec.ErrorMessage}
}

func hashManifest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ListResolutions returns a page of resolution records.
func (s *Service) ListResolutions(limit, cursor int64) ([]domain.ResolutionRecord, error) {
	return s.resols.List(limit, cursor)
}

// Resolution returns one record with items.
func (s *Service) Resolution(id int64) (domain.ResolutionRecord, error) {
	rec, err := s.resols.ByID(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return rec, domain.NewError(domain.ErrPackageNotFound, "resolution not found", nil)
		}
		return rec, err
	}
	return rec, nil
}
