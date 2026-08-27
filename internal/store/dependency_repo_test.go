package store

import "testing"

func TestDependencyRepoSequentialForVersionsKeepsLaterDependencies(t *testing.T) {
	db := newTestDB(t)

	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatalf("disable foreign keys for isolated repository fixture: %v", err)
	}

	packageIDs := make(map[string]int64)
	for _, name := range []string{"app-a", "lib", "app-b"} {
		result, err := db.Exec(
			`INSERT INTO packages(name, created_at) VALUES(?, datetime('now'))`,
			name,
		)
		if err != nil {
			t.Fatalf("register package %s: %v", name, err)
		}
		packageIDs[name], err = result.LastInsertId()
		if err != nil {
			t.Fatalf("read package id for %s: %v", name, err)
		}
	}

	const (
		appAVersionID int64 = 1001
		appBVersionID int64 = 1002
	)
	if _, err := db.Exec(
		`INSERT INTO dependency_declarations(version_id, dep_package_id, constraint_expr, created_at)
		 VALUES(?, ?, ?, datetime('now'))`,
		appBVersionID,
		packageIDs["lib"],
		">=1.0.0",
	); err != nil {
		t.Fatalf("register app-b@1.0.0 dependency on lib >=1.0.0: %v", err)
	}

	repo := NewDependencyRepo(db)
	first, err := repo.ForVersions([]int64{appAVersionID})
	if err != nil {
		t.Fatalf("resolve app-a@1.0.0 dependencies: %v", err)
	}
	if got := first[appAVersionID]; len(got) != 0 {
		t.Fatalf("app-a@1.0.0 should have no dependencies, got %+v", got)
	}

	second, err := repo.ForVersions([]int64{appBVersionID})
	if err != nil {
		t.Fatalf("resolve app-b@1.0.0 dependencies after app-a: %v", err)
	}
	got := second[appBVersionID]
	if len(got) != 1 {
		t.Fatalf("app-b@1.0.0 should retain its lib dependency on the second resolution, got %+v", got)
	}
	if got[0].DepPackageName != "lib" || got[0].Constraint != ">=1.0.0" {
		t.Fatalf("app-b@1.0.0 dependency = %+v, want lib >=1.0.0", got[0])
	}
}
