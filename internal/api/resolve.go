package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/service"
)

type resolveReq struct {
	Manifest struct {
		Dependencies []domain.ManifestDependency `json:"dependencies"`
	} `json:"manifest"`
}

func serviceVersionInput(name string, req versionReq) service.RegisterVersionInput {
	return service.RegisterVersionInput{
		PackageName:  name,
		Version:      req.Version,
		Dependencies: req.Dependencies,
	}
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req resolveReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, domain.NewError(domain.ErrInvalidManifest, "invalid JSON body", nil))
		return
	}
	res, derr := s.svc.Resolve(service.ResolveInput{Dependencies: req.Manifest.Dependencies})
	if derr != nil {
		handleDomainError(w, derr)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) resolutions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	limit, cursor := parseLimitCursor(r)
	recs, err := s.svc.ListResolutions(limit, cursor)
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": recs})
}

func (s *Server) resolution(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/lockfile") {
		s.resolutionLockfile(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/resolutions/")
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "resolution not found", nil))
		return
	}
	rec, err := s.svc.Resolution(id)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}
