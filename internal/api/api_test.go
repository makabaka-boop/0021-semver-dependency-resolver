package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"semver-resolver/internal/service"
	"semver-resolver/internal/store"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(service.New(db))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func doReq(t *testing.T, ts *httptest.Server, method, path string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, ts.URL+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	return res, m
}

func TestHealthz(t *testing.T) {
	ts := newTestServer(t)
	res, _ := doReq(t, ts, "GET", "/healthz", nil)
	if res.StatusCode != 200 {
		t.Fatalf("healthz status = %d", res.StatusCode)
	}
}

func TestRegisterPackageFlow(t *testing.T) {
	ts := newTestServer(t)
	res, m := doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	if res.StatusCode != 201 {
		t.Fatalf("expected 201, got %d body=%v", res.StatusCode, m)
	}
	// idempotent
	res2, _ := doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	if res2.StatusCode != 200 {
		t.Fatalf("expected 200 on duplicate, got %d", res2.StatusCode)
	}
}

func TestRegisterInvalidPackageName(t *testing.T) {
	ts := newTestServer(t)
	res, m := doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "INVALID_Name!"})
	if res.StatusCode != 422 {
		t.Fatalf("expected 422, got %d", res.StatusCode)
	}
	if m["error"] == nil {
		t.Fatal("expected error body")
	}
}

func TestVersionValidation(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "app"})
	res, m := doReq(t, ts, "POST", "/api/v1/packages/app/versions", map[string]any{
		"version":      "not-a-version",
		"dependencies": []any{},
	})
	if res.StatusCode != 422 {
		t.Fatalf("expected 422, got %d body=%v", res.StatusCode, m)
	}
}

func TestRegisterVersionMalformedJSONReturnsInvalidManifestAndServerRemainsHealthy(t *testing.T) {
	ts := newTestServer(t)

	req, err := http.NewRequest(
		http.MethodPost,
		ts.URL+"/api/v1/packages/app/versions",
		bytes.NewBufferString(`{"version":"1.0.0","dependencies":[`),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("malformed version request interrupted the server: %v", err)
	}
	defer res.Body.Close()

	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d body=%v", res.StatusCode, body)
	}
	errBody, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected structured error body, got %v", body)
	}
	if errBody["code"] != "invalid_manifest" {
		t.Fatalf("expected invalid_manifest, got %v", errBody["code"])
	}
	if errBody["message"] != "invalid JSON body" {
		t.Fatalf("expected invalid JSON message, got %v", errBody["message"])
	}

	healthRes, healthBody := doReq(t, ts, http.MethodGet, "/healthz", nil)
	if healthRes.StatusCode != http.StatusOK {
		t.Fatalf("expected server to remain healthy, got %d body=%v", healthRes.StatusCode, healthBody)
	}
	if healthBody["status"] != "ok" {
		t.Fatalf("expected health status ok, got %v", healthBody)
	}
}

func TestResolveMissingDependency(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "app"})
	doReq(t, ts, "POST", "/api/v1/packages/app/versions", map[string]any{
		"version": "1.0.0", "dependencies": []any{map[string]string{"package": "ghost", "constraint": ">=1.0.0"}},
	})
	res, m := doReq(t, ts, "POST", "/api/v1/resolve", map[string]any{
		"manifest": map[string]any{"dependencies": []any{map[string]string{"package": "app", "constraint": ">=1.0.0"}}},
	})
	if res.StatusCode != 409 {
		t.Fatalf("expected 409, got %d body=%v", res.StatusCode, m)
	}
}

func TestFullResolveSuccess(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	doReq(t, ts, "POST", "/api/v1/packages/lib/versions", map[string]any{"version": "1.0.0", "dependencies": []any{}})
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "app"})
	doReq(t, ts, "POST", "/api/v1/packages/app/versions", map[string]any{"version": "1.0.0", "dependencies": []any{map[string]string{"package": "lib", "constraint": ">=1.0.0"}}})

	res, m := doReq(t, ts, "POST", "/api/v1/resolve", map[string]any{
		"manifest": map[string]any{"dependencies": []any{map[string]string{"package": "app", "constraint": ">=1.0.0"}}},
	})
	if res.StatusCode != 200 {
		t.Fatalf("expected 200, got %d body=%v", res.StatusCode, m)
	}
	if m["resolved"] == nil {
		t.Fatal("expected resolved map")
	}
	// history
	res2, m2 := doReq(t, ts, "GET", "/api/v1/resolutions?limit=10", nil)
	if res2.StatusCode != 200 || m2["items"] == nil {
		t.Fatalf("history failed: %d %v", res2.StatusCode, m2)
	}
}

func TestOverrideEndpoints(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	doReq(t, ts, "POST", "/api/v1/packages/lib/versions", map[string]any{"version": "1.0.0", "dependencies": []any{}})
	res, m := doReq(t, ts, "POST", "/api/v1/overrides", map[string]string{"package": "lib", "version": "1.0.0"})
	if res.StatusCode != 201 {
		t.Fatalf("expected 201, got %d body=%v", res.StatusCode, m)
	}
	res2, _ := doReq(t, ts, "GET", "/api/v1/overrides", nil)
	if res2.StatusCode != 200 {
		t.Fatalf("list overrides failed: %d", res2.StatusCode)
	}
	// delete
	req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/overrides/lib", nil)
	dres, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	dres.Body.Close()
	if dres.StatusCode != 204 {
		t.Fatalf("expected 204, got %d", dres.StatusCode)
	}
}

func TestAuditAndSearchEndpoints(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	res, m := doReq(t, ts, "GET", "/api/v1/packages?q=li", nil)
	if res.StatusCode != 200 || m["items"] == nil {
		t.Fatalf("search packages failed: %d %v", res.StatusCode, m)
	}
	res2, m2 := doReq(t, ts, "GET", "/api/v1/audit?entity_type=package", nil)
	if res2.StatusCode != 200 || m2["items"] == nil {
		t.Fatalf("audit failed: %d %v", res2.StatusCode, m2)
	}
}

func TestLockfileEndpoint(t *testing.T) {
	ts := newTestServer(t)
	doReq(t, ts, "POST", "/api/v1/packages", map[string]string{"name": "lib"})
	doReq(t, ts, "POST", "/api/v1/packages/lib/versions", map[string]any{"version": "1.0.0", "dependencies": []any{}})
	res, m := doReq(t, ts, "POST", "/api/v1/resolve", map[string]any{
		"manifest": map[string]any{"dependencies": []any{map[string]string{"package": "lib", "constraint": ">=1.0.0"}}},
	})
	id := m["resolution_id"]
	lres, lm := doReq(t, ts, "GET", "/api/v1/resolutions/"+toString(id)+"/lockfile", nil)
	if lres.StatusCode != 200 || lm["resolved"] == nil {
		t.Fatalf("lockfile failed: %d %v", lres.StatusCode, lm)
	}
	_ = res
}

func toString(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatInt(int64(f), 10)
	}
	return ""
}
