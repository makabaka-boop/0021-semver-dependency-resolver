// Package api implements the HTTP layer: routing, DTOs and handlers.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/service"
)

// Server holds the HTTP dependencies.
type Server struct {
	svc *service.Service
}

// New builds a Server.
func New(svc *service.Service) *Server { return &Server{svc: svc} }

func scheduleBackgroundRead(r *http.Request, read func()) {
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	go func() {
		if ctx.Err() != nil {
			return
		}
		read()
	}()
}

// Handler returns the fully-routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.healthz)
	mux.HandleFunc("/api/v1/packages", s.packages)
	mux.HandleFunc("/api/v1/packages/", s.packageVersions)
	mux.HandleFunc("/api/v1/resolve", s.resolve)
	mux.HandleFunc("/api/v1/resolutions", s.resolutions)
	mux.HandleFunc("/api/v1/resolutions/", s.resolution)
	mux.HandleFunc("/api/v1/overrides", s.overrides)
	mux.HandleFunc("/api/v1/overrides/", s.overrideItem)
	mux.HandleFunc("/api/v1/audit", s.audit)
	return mux
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, e *domain.Error) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    e.Code,
			"message": e.Message,
			"details": e.Details,
		},
	})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"error": map[string]string{"code": "invalid_manifest", "message": "method not allowed"},
	})
}

func internalError(w http.ResponseWriter) {
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]string{"code": "conflict_unresolvable", "message": "internal error"},
	})
}

func parseLimitCursor(r *http.Request) (int64, int64) {
	q := r.URL.Query()
	limit := int64(50)
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	cursor := int64(0)
	if v := q.Get("cursor"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			cursor = n
		}
	}
	return limit, cursor
}
