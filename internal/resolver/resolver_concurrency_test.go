package resolver

import (
	"fmt"
	"runtime"
	"sync"
	"testing"

	"semver-resolver/internal/domain"
)

func TestResolveIndependentDirectDependenciesConcurrently(t *testing.T) {
	const (
		directCount = 8
		callers     = 8
		rounds      = 8
	)

	var (
		pkgs     []domain.Package
		versions []domain.PackageVersion
		deps     = make(map[int64][]domain.DependencyDeclaration)
		manifest []domain.ManifestDependency
		expected = make(map[string]string)
		pkgID    int64 = 1
		versionID int64 = 1
	)
	for i := 0; i < directCount; i++ {
		root := fmt.Sprintf("root-%02d", i)
		middle := fmt.Sprintf("middle-%02d", i)
		leaf := fmt.Sprintf("leaf-%02d", i)

		rootPkgID, middlePkgID, leafPkgID := pkgID, pkgID+1, pkgID+2
		rootVersionID, middleVersionID := versionID, versionID+1
		pkgs = append(pkgs,
			pkg(rootPkgID, root),
			pkg(middlePkgID, middle),
			pkg(leafPkgID, leaf),
		)
		versions = append(versions,
			ver(rootVersionID, rootPkgID, "1.0.0"),
			ver(middleVersionID, middlePkgID, "1.0.0"),
			ver(versionID+2, leafPkgID, "1.0.0"),
		)
		deps[rootVersionID] = []domain.DependencyDeclaration{
			dep(rootVersionID, middlePkgID, middle, ">=1.0.0"),
		}
		deps[middleVersionID] = []domain.DependencyDeclaration{
			dep(middleVersionID, leafPkgID, leaf, ">=1.0.0"),
		}
		manifest = append(manifest, domain.ManifestDependency{Package: root, Constraint: ">=1.0.0"})
		expected[root], expected[middle], expected[leaf] = "1.0.0", "1.0.0", "1.0.0"
		pkgID += 3
		versionID += 3
	}

	r := buildResolver(t, pkgs, versions, deps)
	previousProcs := runtime.GOMAXPROCS(4)
	t.Cleanup(func() { runtime.GOMAXPROCS(previousProcs) })

	start := make(chan struct{})
	var ready, done sync.WaitGroup
	failures := make(chan error, callers)
	ready.Add(callers)
	done.Add(callers)
	for caller := 0; caller < callers; caller++ {
		go func(caller int) {
			defer done.Done()
			ready.Done()
			<-start

			for round := 0; round < rounds; round++ {
				result, resolveErr := r.Resolve(manifest)
				if resolveErr != nil {
					failures <- fmt.Errorf("caller %d round %d: unexpected error: %v", caller, round, resolveErr)
					return
				}
				if len(result.Diagnostics) != 0 {
					failures <- fmt.Errorf("caller %d round %d: unexpected diagnostics: %v", caller, round, result.Diagnostics)
					return
				}
				if len(result.Resolved) != len(expected) {
					failures <- fmt.Errorf("caller %d round %d: resolved %d packages, want %d: %v", caller, round, len(result.Resolved), len(expected), result.Resolved)
					return
				}
				for name, want := range expected {
					if got := result.Resolved[name]; got != want {
						failures <- fmt.Errorf("caller %d round %d: %s resolved to %q, want %q", caller, round, name, got, want)
						return
					}
				}
			}
		}(caller)
	}

	ready.Wait()
	close(start)
	done.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
}
