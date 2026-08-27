package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"semver-resolver/internal/domain"
)

type overrideReq struct {
	Package string `json:"package"`
	Version string `json:"version"`
}

func (s *Server) overrides(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createOverride(w, r)
	case http.MethodGet:
		s.listOverrides(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) overrideItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/overrides/")
	if name == "" {
		writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "missing package name", nil))
		return
	}
	if err := s.svc.RemoveOverride(name); err != nil {
		handleDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createOverride(w http.ResponseWriter, r *http.Request) {
	var req overrideReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, domain.NewError(domain.ErrInvalidManifest, "invalid JSON body", nil))
		return
	}
	o, created, err := s.svc.RegisterOverride(req.Package, req.Version)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, o)
}

func (s *Server) listOverrides(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListOverrides()
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
