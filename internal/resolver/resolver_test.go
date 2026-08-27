package resolver

import (
	"fmt"
	"strings"
	"testing"

	"semver-resolver/internal/domain"
)

func pkg(id int64, name string, vers ...string) domain.Package {
	return domain.Package{ID: id, Name: name}
}

func ver(id int64, pkgID int64, v string) domain.PackageVersion {
	return domain.PackageVersion{ID: id, PackageID: pkgID, Version: v}
}

func dep(versionID, depPkgID int64, depName, c string) domain.DependencyDeclaration {
	return domain.DependencyDeclaration{VersionID: versionID, DepPackageID: depPkgID, DepPackageName: depName, Constraint: c}
}

func buildResolver(t *testing.T, pkgs []domain.Package, vers []domain.PackageVersion, deps map[int64][]domain.DependencyDeclaration) *Resolver {
	t.Helper()
	return New(pkgs, vers, deps)
}

func TestLinearResolution(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "lib"), pkg(2, "app")}
	vers := []domain.PackageVersion{
		ver(1, 1, "1.0.0"),
		ver(2, 1, "1.5.0"),
		ver(3, 2, "1.0.0"),
	}
	deps := map[int64][]domain.DependencyDeclaration{
		3: {dep(3, 1, "lib", ">=1.0.0")},
	}
	r := buildResolver(t, pkgs, vers, deps)
	res, err := r.Resolve([]domain.ManifestDependency{{Package: "app", Constraint: ">=1.0.0"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Resolved["app"] != "1.0.0" || res.Resolved["lib"] != "1.5.0" {
		t.Fatalf("unexpected resolution: %v", res.Resolved)
	}
}

func TestDiamondResolution(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "lib"), pkg(2, "mid-a"), pkg(3, "mid-b"), pkg(4, "app")}
	vers := []domain.PackageVersion{
		ver(1, 1, "1.0.0"), ver(2, 1, "1.1.0"), ver(3, 1, "1.2.0"),
		ver(4, 2, "1.0.0"), ver(5, 3, "1.0.0"), ver(6, 4, "1.0.0"),
	}
	deps := map[int64][]domain.DependencyDeclaration{
		4: {dep(4, 1, "lib", ">=1.0.0")},
		5: {dep(5, 1, "lib", ">=1.1.0")},
		6: {dep(6, 2, "mid-a", ">=1.0.0"), dep(6, 3, "mid-b", ">=1.0.0")},
	}
	r := buildResolver(t, pkgs, vers, deps)
	res, err := r.Resolve([]domain.ManifestDependency{{Package: "app", Constraint: ">=1.0.0"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Resolved["lib"] != "1.2.0" {
		t.Fatalf("expected lib@1.2.0 (fewest conflicts), got %v", res.Resolved["lib"])
	}
}

func TestCircularDependency(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "a"), pkg(2, "b")}
	vers := []domain.PackageVersion{ver(1, 1, "1.0.0"), ver(2, 2, "1.0.0")}
	deps := map[int64][]domain.DependencyDeclaration{
		1: {dep(1, 2, "b", ">=1.0.0")},
		2: {dep(2, 1, "a", ">=1.0.0")},
	}
	r := buildResolver(t, pkgs, vers, deps)
	_, err := r.Resolve([]domain.ManifestDependency{{Package: "a", Constraint: ">=1.0.0"}})
	if err == nil {
		t.Fatal("expected circular dependency error")
	}
	if err.Code != domain.ErrCircularDependency {
		t.Fatalf("expected circular_dependency, got %s", err.Code)
	}
}

func TestVersionMissing(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "app")}
	vers := []domain.PackageVersion{ver(1, 1, "1.0.0")}
	r := buildResolver(t, pkgs, vers, map[int64][]domain.DependencyDeclaration{})
	_, err := r.Resolve([]domain.ManifestDependency{{Package: "missing", Constraint: ">=1.0.0"}})
	if err == nil || err.Code != domain.ErrVersionMissing {
		t.Fatalf("expected version_missing, got %v", err)
	}
}

func TestRangeUnsatisfiable(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "lib")}
	vers := []domain.PackageVersion{ver(1, 1, "1.0.0")}
	r := buildResolver(t, pkgs, vers, map[int64][]domain.DependencyDeclaration{})
	_, err := r.Resolve([]domain.ManifestDependency{{Package: "lib", Constraint: ">=2.0.0"}})
	if err == nil || err.Code != domain.ErrRangeUnsatisfiable {
		t.Fatalf("expected range_unsatisfiable, got %v", err)
	}
}

func TestConflictUnresolvable(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "lib"), pkg(2, "a"), pkg(3, "b")}
	vers := []domain.PackageVersion{
		ver(1, 1, "1.0.0"), ver(2, 1, "2.0.0"),
		ver(3, 2, "1.0.0"), ver(4, 3, "1.0.0"),
	}
	deps := map[int64][]domain.DependencyDeclaration{
		3: {dep(3, 1, "lib", ">=1.0.0 <2.0.0")},
		4: {dep(4, 1, "lib", ">=2.0.0")},
	}
	r := buildResolver(t, pkgs, vers, deps)
	_, err := r.Resolve([]domain.ManifestDependency{
		{Package: "a", Constraint: ">=1.0.0"},
		{Package: "b", Constraint: ">=1.0.0"},
	})
	if err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestResolveDoesNotReuseSelectionsAcrossIndependentManifests(t *testing.T) {
	pkgs := []domain.Package{
		pkg(1, "lib"),
		pkg(2, "app-a"),
		pkg(3, "app-b"),
	}
	vers := []domain.PackageVersion{
		ver(1, 1, "1.5.0"),
		ver(2, 1, "2.1.0"),
		ver(3, 2, "1.0.0"),
		ver(4, 3, "1.0.0"),
	}
	deps := map[int64][]domain.DependencyDeclaration{
		3: {dep(3, 1, "lib", "<2.0.0")},
		4: {dep(4, 1, "lib", ">=2.0.0")},
	}

	shared := buildResolver(t, pkgs, vers, deps)
	first, firstErr := shared.Resolve([]domain.ManifestDependency{
		{Package: "app-a", Constraint: "1.0.0"},
	})
	firstCode := "<nil>"
	if firstErr != nil {
		firstCode = string(firstErr.Code)
	}
	t.Logf("first resolve: resolved=%v error_code=%s error=%v diagnostics=%v",
		resolvedPackages(first), firstCode, firstErr, diagnosticsFor(first))

	if firstErr != nil {
		t.Errorf("first resolve returned error code %s: %v", firstErr.Code, firstErr)
	} else {
		assertResolvedExactly(t, first, map[string]string{
			"app-a": "1.0.0",
			"lib":   "1.5.0",
		})
	}

	second, secondErr := shared.Resolve([]domain.ManifestDependency{
		{Package: "app-b", Constraint: "1.0.0"},
	})
	secondCode := "<nil>"
	if secondErr != nil {
		secondCode = string(secondErr.Code)
	}
	secondDiagnostics := diagnosticsFor(second)
	t.Logf("second resolve on shared resolver: resolved=%v error_code=%s error=%v diagnostics=%v",
		resolvedPackages(second), secondCode, secondErr, secondDiagnostics)

	// Resolve the same second manifest on a fresh instance as a control, so the
	// test records whether its observable result depends on the preceding call.
	fresh := buildResolver(t, pkgs, vers, deps)
	freshSecond, freshSecondErr := fresh.Resolve([]domain.ManifestDependency{
		{Package: "app-b", Constraint: "1.0.0"},
	})
	freshCode := "<nil>"
	if freshSecondErr != nil {
		freshCode = string(freshSecondErr.Code)
	}
	t.Logf("second manifest on fresh resolver: resolved=%v error_code=%s error=%v diagnostics=%v",
		resolvedPackages(freshSecond), freshCode, freshSecondErr, diagnosticsFor(freshSecond))

	if freshSecondErr != nil {
		t.Errorf("fresh resolver returned error code %s for second manifest: %v", freshSecondErr.Code, freshSecondErr)
	} else {
		assertResolvedExactly(t, freshSecond, map[string]string{
			"app-b": "1.0.0",
			"lib":   "2.1.0",
		})
	}

	if secondErr != nil {
		if secondErr.Code != domain.ErrConflictUnresolvable {
			t.Errorf("second resolve error code = %s, want %s", secondErr.Code, domain.ErrConflictUnresolvable)
		}
		if !strings.Contains(secondErr.Error(), "conflict on lib: already 1.5.0 but constraint is >=2.0.0") {
			t.Errorf("second resolve error = %q, want lib selection conflict details", secondErr.Error())
		}
		if !strings.Contains(secondDiagnostics, "lib") {
			t.Errorf("second resolve diagnostics = %q, want diagnostic text mentioning lib", secondDiagnostics)
		}
		t.Errorf("second resolve unexpectedly failed with business error code %s: %v", secondErr.Code, secondErr)
		return
	}

	assertResolvedExactly(t, second, map[string]string{
		"app-b": "1.0.0",
		"lib":   "2.1.0",
	})
	if _, ok := second.Resolved["app-a"]; ok {
		t.Errorf("second resolve contains package from first manifest: %v", second.Resolved)
	}
}

func resolvedPackages(result *Result) map[string]string {
	if result == nil {
		return nil
	}
	return result.Resolved
}

func diagnosticsFor(result *Result) string {
	if result == nil {
		return "<nil>"
	}
	return fmt.Sprint(result.Diagnostics)
}

func assertResolvedExactly(t *testing.T, result *Result, want map[string]string) {
	t.Helper()
	if result == nil {
		t.Errorf("resolution result is nil, want %v", want)
		return
	}
	if len(result.Resolved) != len(want) {
		t.Errorf("resolved packages = %v, want exactly %v", result.Resolved, want)
	}
	for name, version := range want {
		if got := result.Resolved[name]; got != version {
			t.Errorf("resolved %s = %q, want %q (all resolved: %v)", name, got, version, result.Resolved)
		}
	}
}
