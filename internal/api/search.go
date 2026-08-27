package api

import (
	"net/http"
)

// searchPackages handles GET /api/v1/packages with optional ?q= substring.
func (s *Server) searchPackages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	limit, cursor := parseLimitCursor(r)
	q := r.URL.Query().Get("q")
	var items any
	if q == "" {
		pkgs, err := s.svc.ListPackages(limit, cursor)
		if err != nil {
			internalError(w)
			return
		}
		items = pkgs
	} else {
		pkgs, err := s.svc.SearchPackages(q, limit, cursor)
		if err != nil {
			internalError(w)
			return
		}
		items = pkgs
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// searchVersions handles GET /api/v1/packages/{name}/versions with ?q=.
func (s *Server) searchVersions(w http.ResponseWriter, r *http.Request, name string) {
	limit, cursor := parseLimitCursor(r)
	q := r.URL.Query().Get("q")
	var items any
	if q == "" {
		vers, err := s.svc.ListVersions(name)
		if err != nil {
			handleDomainError(w, err)
			return
		}
		items = vers
	} else {
		vers, err := s.svc.SearchVersions(name, q, limit, cursor)
		if err != nil {
			handleDomainError(w, err)
			return
		}
		items = vers
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
