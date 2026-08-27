package api

import (
	"net/http"
	"strconv"

	"semver-resolver/internal/service"
)

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	q := r.URL.Query()
	entityID := int64(0)
	if v := q.Get("entity_id"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			entityID = n
		}
	}
	limit, cursor := parseLimitCursor(r)
	items, err := s.svc.ListAuditContext(r.Context(), service.AuditQuery{
		EntityType: q.Get("entity_type"),
		EntityID:   entityID,
		Action:     q.Get("action"),
		Limit:      limit,
		Cursor:     cursor,
	})
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
