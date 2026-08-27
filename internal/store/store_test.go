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
