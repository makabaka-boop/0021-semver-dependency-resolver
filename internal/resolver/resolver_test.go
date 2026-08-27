package resolver

import (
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

func TestResolveCallsOnSameInstanceAreIndependent(t *testing.T) {
	pkgs := []domain.Package{pkg(1, "lib")}
	vers := []domain.PackageVersion{
		ver(1, 1, "1.0.0"),
		ver(2, 1, "2.0.0"),
	}
	deps := map[int64][]domain.DependencyDeclaration{}

	shared := buildResolver(t, pkgs, vers, deps)
	first, firstErr := shared.Resolve([]domain.ManifestDependency{
		{Package: "lib", Constraint: ">=2.0.0"},
	})
	second, secondErr := shared.Resolve([]domain.ManifestDependency{
		{Package: "lib", Constraint: "<2.0.0"},
	})

	fresh := buildResolver(t, pkgs, vers, deps)
	freshResult, freshErr := fresh.Resolve([]domain.ManifestDependency{
		{Package: "lib", Constraint: "<2.0.0"},
	})

	versionOf := func(result *Result) string {
		if result == nil || result.Resolved == nil {
			return ""
		}
		return result.Resolved["lib"]
	}
	errorCode := func(err *domain.Error) string {
		if err == nil {
			return ""
		}
		return string(err.Code)
	}
	diagnosticsOf := func(result *Result) []Diagnostic {
		if result == nil {
			return nil
		}
		return result.Diagnostics
	}

	t.Logf("shared first constraint=>=2.0.0 version=%q error_code=%q diagnostics=%+v",
		versionOf(first), errorCode(firstErr), diagnosticsOf(first))
	t.Logf("shared second constraint=<2.0.0 version=%q error_code=%q diagnostics=%+v",
		versionOf(second), errorCode(secondErr), diagnosticsOf(second))
	t.Logf("fresh constraint=<2.0.0 version=%q error_code=%q diagnostics=%+v",
		versionOf(freshResult), errorCode(freshErr), diagnosticsOf(freshResult))

	if firstErr != nil {
		t.Errorf("first shared-instance resolve returned error_code=%q, want success: %v", firstErr.Code, firstErr)
	} else if got := versionOf(first); got != "2.0.0" {
		t.Errorf("first shared-instance resolve selected lib@%q, want 2.0.0", got)
	}

	if secondErr != nil {
		if secondErr.Code == domain.ErrConflictUnresolvable {
			t.Errorf("second shared-instance resolve returned conflict_unresolvable with diagnostics=%+v, want lib@1.0.0", diagnosticsOf(second))
		} else {
			t.Errorf("second shared-instance resolve returned error_code=%q with diagnostics=%+v, want success selecting lib@1.0.0", secondErr.Code, diagnosticsOf(second))
		}
	} else if got := versionOf(second); got != "1.0.0" {
		t.Errorf("second shared-instance resolve selected lib@%q, want 1.0.0", got)
	}

	if freshErr != nil {
		t.Errorf("fresh-instance resolve returned error_code=%q, want success: %v", freshErr.Code, freshErr)
	} else if got := versionOf(freshResult); got != "1.0.0" {
		t.Errorf("fresh-instance resolve selected lib@%q, want 1.0.0", got)
	}
}
