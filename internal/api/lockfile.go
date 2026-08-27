package api

import (
	"net/http"
	"strconv"
	"strings"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/service"
)

// lockfile handlers export a lock artifact for a successful resolution.
func (s *Server) resolutionLockfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/resolutions/")
	idStr := strings.TrimSuffix(rest, "/lockfile")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "resolution not found", nil))
		return
	}
	lf, err := service.NewLockfileService(s.svc).Generate(id)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="lockfile.json"`)
	writeJSON(w, http.StatusOK, lf)
}
