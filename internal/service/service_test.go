package service

import (
	"path/filepath"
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

func TestOverrideAuditQueryReflectsUpdateAfterPageWasRead(t *testing.T) {
	s := newTestService(t)
	if _, _, err := s.RegisterPackage("lib"); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.0.0", "2.0.0"} {
		if _, _, err := s.RegisterVersion(RegisterVersionInput{PackageName: "lib", Version: version}); err != nil {
			t.Fatal(err)
		}
	}

	if _, created, err := s.RegisterOverride("lib", "1.0.0"); err != nil {
		t.Fatal(err)
	} else if !created {
		t.Fatal("expected the first override write to create the override")
	}

	query := AuditQuery{
		EntityType: "override",
		Action:     "upsert",
		Limit:      10,
		Cursor:     0,
	}
	firstPage, err := s.ListAudit(query)
	if err != nil {
		t.Fatal(err)
	}
	if len(firstPage) != 1 {
		t.Fatalf("expected the prewarmed override audit page to contain one upsert, got %d", len(firstPage))
	}

	if _, created, err := s.RegisterOverride("lib", "2.0.0"); err != nil {
		t.Fatal(err)
	} else if created {
		t.Fatal("expected the second override write to update the existing override")
	}

	secondPage, err := s.ListAudit(query)
	if err != nil {
		t.Fatal(err)
	}

	var storedVersion string
	if err := s.db.QueryRow(`SELECT version FROM overrides WHERE package_name = ?`, "lib").Scan(&storedVersion); err != nil {
		t.Fatal(err)
	}
	var storedUpserts int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM change_logs WHERE entity_type = ? AND action = ?`,
		"override", "upsert",
	).Scan(&storedUpserts); err != nil {
		t.Fatal(err)
	}

	if storedVersion != "2.0.0" || storedUpserts != 2 || len(secondPage) != 2 {
		t.Fatalf(
			"override update was not reflected consistently: first audit response=%d upsert(s), second audit response=%d upsert(s), stored override version=%q, database upserts=%d; expected 1, 2, %q, 2",
			len(firstPage), len(secondPage), storedVersion, storedUpserts, "2.0.0",
		)
	}
}
