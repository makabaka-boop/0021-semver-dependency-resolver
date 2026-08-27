package api

import (
	"bytes"
	"encoding/json"
	"io"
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

func TestListVersionsReturnsRegisteredVersionJSON(t *testing.T) {
	ts := newTestServer(t)

	packageStatus, packageBody := doRawJSONReq(t, ts, http.MethodPost, "/api/v1/packages", packageReq{Name: "lib"})
	if packageStatus != http.StatusCreated {
		t.Fatalf("register package status = %d, body = %q; want %d", packageStatus, packageBody, http.StatusCreated)
	}

	versionStatus, versionBody := doRawJSONReq(t, ts, http.MethodPost, "/api/v1/packages/lib/versions", map[string]any{
		"version":      "1.0.0",
		"dependencies": []any{},
	})
	if versionStatus != http.StatusCreated {
		t.Fatalf("register version status = %d, body = %q; want %d", versionStatus, versionBody, http.StatusCreated)
	}

	listStatus, listBody := doRawJSONReq(t, ts, http.MethodGet, "/api/v1/packages/lib/versions", nil)
	if listStatus != http.StatusOK {
		t.Fatalf("list versions status = %d, body = %q; want %d", listStatus, listBody, http.StatusOK)
	}
	if len(bytes.TrimSpace(listBody)) == 0 {
		t.Fatalf("list versions status = %d, body = %q; want non-empty JSON containing lib version 1.0.0", listStatus, listBody)
	}

	var response struct {
		Items []struct {
			Version string `json:"version"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listBody, &response); err != nil {
		t.Fatalf("list versions status = %d, body = %q; invalid JSON: %v", listStatus, listBody, err)
	}
	for _, item := range response.Items {
		if item.Version == "1.0.0" {
			return
		}
	}
	t.Fatalf("list versions status = %d, body = %q; want items to contain lib version 1.0.0", listStatus, listBody)
}

func doRawJSONReq(t *testing.T, ts *httptest.Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, ts.URL+path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	responseBody, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, responseBody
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
