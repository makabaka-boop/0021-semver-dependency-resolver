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
