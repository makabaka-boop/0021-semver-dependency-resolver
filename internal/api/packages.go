package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"semver-resolver/internal/domain"
)

type packageReq struct {
	Name string `json:"name"`
}

type versionReq struct {
	Version      string                      `json:"version"`
	Dependencies []domain.ManifestDependency `json:"dependencies"`
}

func (s *Server) packages(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.createPackage(w, r)
	case http.MethodGet:
		s.listPackages(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) createPackage(w http.ResponseWriter, r *http.Request) {
	var req packageReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, domain.NewError(domain.ErrInvalidManifest, "invalid JSON body", nil))
		return
	}
	pkg, created, err := s.svc.RegisterPackage(req.Name)
	if err != nil {
		handleDomainError(w, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, pkg)
}

func (s *Server) listPackages(w http.ResponseWriter, r *http.Request) {
	s.searchPackages(w, r)
}

func (s *Server) packageVersions(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "missing package name", nil))
		return
	}
	name := parts[0]
	if len(parts) > 1 && parts[1] != "versions" {
		writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "not found", nil))
		return
	}
	switch r.Method {
	case http.MethodPost:
		// POST /api/v1/packages/{name}/versions
		if len(parts) != 2 || parts[1] != "versions" {
			writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "not found", nil))
			return
		}
		defer s.versionRegisterMu.Unlock()
		s.createVersion(w, r, name)
	case http.MethodGet:
		if len(parts) != 2 || parts[1] != "versions" {
			writeError(w, http.StatusNotFound, domain.NewError(domain.ErrPackageNotFound, "not found", nil))
			return
		}
		s.listVersions(w, name, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) createVersion(w http.ResponseWriter, r *http.Request, name string) {
	var req versionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusUnprocessableEntity, domain.NewError(domain.ErrInvalidManifest, "invalid JSON body", nil))
		return
	}
	s.versionRegisterMu.Lock()
	v, created, err := s.svc.RegisterVersion(serviceVersionInput(name, req))
	if err != nil {
		handleDomainError(w, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, v)
}

func (s *Server) listVersions(w http.ResponseWriter, name string, r *http.Request) {
	s.searchVersions(w, r, name)
}

func handleDomainError(w http.ResponseWriter, err error) {
	de, ok := err.(*domain.Error)
	if !ok {
		internalError(w)
		return
	}
	var status int
	switch de.Code {
	case domain.ErrInvalidManifest, domain.ErrInvalidSemver, domain.ErrInvalidPackageName, domain.ErrInvalidConstraint:
		status = http.StatusUnprocessableEntity
	case domain.ErrPackageNotFound:
		status = http.StatusNotFound
	case domain.ErrVersionMissing, domain.ErrRangeUnsatisfiable, domain.ErrCircularDependency, domain.ErrConflictUnresolvable:
		status = http.StatusConflict
	default:
		status = http.StatusInternalServerError
	}
	writeError(w, status, de)
}
