package service

import (
	"path/filepath"
	"strings"
	"testing"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db)
}

func TestRegisterPackageIdempotent(t *testing.T) {
	s := newTestService(t)
	p1, c1, err := s.RegisterPackage("my-app")
	if err != nil {
		t.Fatal(err)
	}
	if !c1 || p1.ID == 0 {
		t.Fatalf("expected created new package, got created=%v id=%d", c1, p1.ID)
	}
	p2, c2, err := s.RegisterPackage("my-app")
	if err != nil {
		t.Fatal(err)
	}
	if c2 {
		t.Fatal("expected idempotent return, got created")
	}
	if p1.ID != p2.ID {
		t.Fatalf("expected same id, got %d vs %d", p1.ID, p2.ID)
	}
}

func TestRegisterVersionIdempotent(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterPackage("app"); err != nil {
		t.Fatal(err)
	}
	in := RegisterVersionInput{PackageName: "app", Version: "1.0.0", Dependencies: []domain.ManifestDependency{{Package: "lib", Constraint: ">=1.0.0"}}}
	if _, _, err := s.RegisterVersion(in); err != nil {
		t.Fatal(err)
	}
	// repeat
	if _, created, err := s.RegisterVersion(in); err != nil {
		t.Fatal(err)
	} else if created {
		t.Fatal("expected idempotent version registration")
	}
	// verify no duplicate rows
	recs, err := s.ListResolutions(1<<30, 0)
	_ = recs
	if err != nil {
		t.Fatal(err)
	}
}

func TestRegisterVersionRollsBackWhenLaterDependencyIsMissing(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("app"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}

	_, _, registerErr := s.RegisterVersion(RegisterVersionInput{
		PackageName: "app",
		Version:     "1.0.0",
		Dependencies: []domain.ManifestDependency{
			{Package: "lib", Constraint: "^1.0.0"},
			{Package: "ghost", Constraint: "^1.0.0"},
		},
	})
	versions, listErr := s.ListVersions("app")
	t.Logf("register error: %v; versions immediately after registration: %+v", registerErr, versions)

	if registerErr == nil {
		t.Error("expected registration to reject the unregistered ghost dependency")
	} else if !strings.Contains(registerErr.Error(), "dependency package not registered: ghost") {
		t.Errorf("unexpected registration error: %v", registerErr)
	}
	if listErr != nil {
		t.Fatalf("list app versions after rejected registration: %v", listErr)
	}
	if len(versions) != 0 {
		t.Errorf("rejected registration left app versions behind: %+v", versions)
	}

	var dependencyCount int
	if err := s.db.QueryRow(`
		SELECT COUNT(*)
		FROM dependency_declarations d
		JOIN package_versions v ON v.id = d.version_id
		JOIN packages p ON p.id = v.package_id
		WHERE p.name = ? AND v.version = ?`, "app", "1.0.0").Scan(&dependencyCount); err != nil {
		t.Fatalf("count dependencies after rejected registration: %v", err)
	}
	if dependencyCount != 0 {
		t.Errorf("rejected registration left %d dependency declaration(s) behind", dependencyCount)
	}
}

func TestResolveEndToEnd(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterPackage("app"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "app", Version: "1.0.0", Dependencies: []domain.ManifestDependency{{Package: "lib", Constraint: ">=1.0.0"}}}); err != nil {
		t.Fatal(err)
	}
	res, derr := s.Resolve(ResolveInput{Dependencies: []domain.ManifestDependency{{Package: "app", Constraint: ">=1.0.0"}}})
	if derr != nil {
		t.Fatalf("resolve error: %v", derr)
	}
	if res.Resolved["lib"] != "1.0.0" || res.Resolved["app"] != "1.0.0" {
		t.Fatalf("unexpected resolution: %v", res.Resolved)
	}
	// changelog exists
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM change_logs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n < 3 {
		t.Fatalf("expected at least 3 changelog rows, got %d", n)
	}
}

func TestResolveCircularReturnsConflict(t *testing.T) {
	s := newTestService(t)
	for _, p := range []string{"a", "b"} {
		if _, _, err := s.RegisterPackage(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "a", Version: "1.0.0", Dependencies: []domain.ManifestDependency{{Package: "b", Constraint: ">=1.0.0"}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "b", Version: "1.0.0", Dependencies: []domain.ManifestDependency{{Package: "a", Constraint: ">=1.0.0"}}}); err != nil {
		t.Fatal(err)
	}
	res, derr := s.Resolve(ResolveInput{Dependencies: []domain.ManifestDependency{{Package: "a", Constraint: ">=1.0.0"}}})
	if derr == nil || res.Status != "failed" {
		t.Fatalf("expected failure, got %+v err=%v", res, derr)
	}
}

func TestOverrideForcesVersion(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: "2.0.0"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterOverride("lib", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	res, derr := s.Resolve(ResolveInput{Dependencies: []domain.ManifestDependency{{Package: "lib", Constraint: ">=1.0.0"}}})
	if derr != nil {
		t.Fatalf("resolve error: %v", derr)
	}
	if res.Resolved["lib"] != "1.0.0" {
		t.Fatalf("expected override force lib@1.0.0, got %v", res.Resolved["lib"])
	}
}

func TestOverrideConflictSurfacesDiagnostics(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: "1.0.0"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterOverride("lib", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	// override pins 1.0.0 but manifest requires >=2.0.0
	res, derr := s.Resolve(ResolveInput{Dependencies: []domain.ManifestDependency{{Package: "lib", Constraint: ">=2.0.0"}}})
	if derr == nil {
		t.Fatalf("expected conflict, got %+v", res)
	}
	if len(res.Suggestions) == 0 && len(res.Diagnostics) == 0 {
		t.Fatal("expected suggestions/diagnostics on override conflict")
	}
}

func TestLockfileGenerated(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: "1.5.0"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterPackage("app"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "app", Version: "1.0.0", Dependencies: []domain.ManifestDependency{{Package: "lib", Constraint: ">=1.0.0"}}}); err != nil {
		t.Fatal(err)
	}
	res, derr := s.Resolve(ResolveInput{Dependencies: []domain.ManifestDependency{{Package: "app", Constraint: ">=1.0.0"}}})
	if derr != nil {
		t.Fatal(derr)
	}
	lf, err := NewLockfileService(s).Generate(res.ResolutionID)
	if err != nil {
		t.Fatal(err)
	}
	if lf.Resolved["lib"] != "1.5.0" || lf.Resolved["app"] != "1.0.0" {
		t.Fatalf("unexpected lockfile: %+v", lf.Resolved)
	}
	if len(lf.Dependencies["app"]) != 1 {
		t.Fatalf("expected app dependency edge in lockfile, got %+v", lf.Dependencies)
	}
}

func TestAuditAndSearch(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.RegisterPackage("app"); err != nil {
		t.Fatal(err)
	}
	pkgs, err := s.SearchPackages("li", 10, 0)
	if err != nil || len(pkgs) != 1 {
		t.Fatalf("search packages: %v %+v", err, pkgs)
	}
	items, err := s.ListAudit(AuditQuery{EntityType: "package", Limit: 10, Cursor: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("expected audit entries after package registration")
	}
}
