package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"semver-resolver/internal/service"
	"semver-resolver/internal/store"
)

func TestAuditFullPageProducerOwnsChannelClosure(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "audit-full-page.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	svc := service.New(db)
	for i := 0; i < 50; i++ {
		pkg, created, err := svc.RegisterPackage(fmt.Sprintf("audit-page-%02d", i))
		if err != nil {
			t.Fatalf("register package %d: %v", i, err)
		}
		if !created || pkg.ID == 0 {
			t.Fatalf("register package %d: created=%v id=%d", i, created, pkg.ID)
		}
	}

	server := &Server{svc: svc}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/audit?entity_type=package&limit=50", nil)
	recorder := httptest.NewRecorder()

	ready := make(chan struct{})
	start := make(chan struct{})
	var requestDone sync.WaitGroup
	requestDone.Add(1)
	go func() {
		defer requestDone.Done()
		close(ready)
		<-start
		server.audit(recorder, req)
	}()

	<-ready
	close(start)
	requestDone.Wait()

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET audit status = %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&response); err != nil {
		t.Fatalf("decode audit response: %v", err)
	}
	if len(response.Items) != 50 {
		t.Fatalf("GET audit returned %d items, want exactly 50", len(response.Items))
	}
}
