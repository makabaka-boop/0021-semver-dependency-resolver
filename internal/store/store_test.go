package store

import (
	"path/filepath"
	"testing"
)

func newTestDB(t *testing.T) *DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestOverrideRepoRead(t *testing.T) {
	db := newTestDB(t)
	_, _ = db.Exec(`INSERT INTO overrides(package_name, version, created_at) VALUES('lib','1.0.0',datetime('now'))`)
	ov := NewOverrideRepo(db)
	got, err := ov.ByPackage("lib")
	if err != nil || got.Version != "1.0.0" {
		t.Fatalf("ByPackage: %+v err=%v", got, err)
	}
	items, err := ov.List()
	if err != nil || len(items) != 1 {
		t.Fatalf("List: %+v err=%v", items, err)
	}
}

func TestAuditRepoListFilter(t *testing.T) {
	db := newTestDB(t)
	ar := NewAuditRepo(db)
	// seed two change logs directly
	_, _ = db.Exec(`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES('package',1,'create','{}','{}',datetime('now'))`)
	_, _ = db.Exec(`INSERT INTO change_logs(entity_type, entity_id, action, before_json, after_json, created_at) VALUES('resolution',2,'resolve','{}','{}',datetime('now'))`)
	items, err := ar.List(AuditFilter{EntityType: "package", Limit: 10, Cursor: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].EntityType != "package" {
		t.Fatalf("unexpected audit items: %+v", items)
	}
}

func TestSearchRepoPackages(t *testing.T) {
	db := newTestDB(t)
	pr := NewPackageRepo(db)
	_, _, _ = pr.Create("lib")
	_, _, _ = pr.Create("app")
	_, _, _ = pr.Create("lib-extra")
	sr := NewSearchRepo(db)
	items, err := sr.Packages("lib", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 matches for 'lib', got %d", len(items))
	}
}

func TestPackageRepoListReflectsPackagesCreatedAfterEarlierList(t *testing.T) {
	db := newTestDB(t)
	packages := NewPackageRepo(db)

	alpha, created, err := packages.Create("alpha")
	if err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	if !created || alpha.Name != "alpha" {
		t.Fatalf("create alpha result: package=%+v created=%v", alpha, created)
	}

	const limit, cursor int64 = 10, 0
	first, err := packages.List(limit, cursor)
	if err != nil {
		t.Fatalf("first list: %v", err)
	}
	if len(first) != 1 || first[0].Name != "alpha" {
		t.Fatalf("first list with limit=%d cursor=%d: %+v", limit, cursor, first)
	}

	beta, created, err := packages.Create("beta")
	if err != nil {
		t.Fatalf("create beta after first list: %v", err)
	}
	if !created || beta.Name != "beta" {
		t.Fatalf("create beta result: package=%+v created=%v", beta, created)
	}
	storedBeta, err := packages.ByName("beta")
	if err != nil {
		t.Fatalf("read committed beta by name: %v", err)
	}
	if storedBeta.ID != beta.ID || storedBeta.Name != "beta" {
		t.Fatalf("committed beta mismatch: created=%+v stored=%+v", beta, storedBeta)
	}

	second, err := packages.List(limit, cursor)
	if err != nil {
		t.Fatalf("second list with same pagination: %v", err)
	}
	if len(second) != 2 || second[0].Name != "alpha" || second[1].Name != "beta" {
		t.Fatalf("package list remained stale after successful beta creation: first=%+v createdBeta=%+v second=%+v", first, beta, second)
	}
}
