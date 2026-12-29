package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/runner"
	"modellens/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	lg, err := logger.New(dir)
	if err != nil {
		t.Fatalf("init logger: %v", err)
	}
	t.Cleanup(func() { _ = lg.Close() })

	client := provider.NewClient()
	client.Logger = lg
	fpMgr := probe.NewFingerprintManager(dir)
	rn := runner.New(st, client, fpMgr, lg)
	srv := NewServer(st, client, fpMgr, rn, lg, dir, nil)
	return srv.Handler()
}

func TestSettingsDrawTimeoutAPI(t *testing.T) {
	h := newTestServer(t)

	// 1. GET /api/settings returns default 600s
	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/settings status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Settings map[string]string `json:"settings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode GET /api/settings: %v", err)
	}
	if got := payload.Settings[probe.DrawTimeoutSettingKey]; got != "600" {
		t.Fatalf("default draw_timeout_sec = %q, want %q", got, "600")
	}

	// 2. PUT /api/settings rejects invalid or out-of-range draw_timeout_sec with 400
	for _, bad := range []string{"", "abc", "59", "3601", "-10"} {
		body, _ := json.Marshal(map[string]string{probe.DrawTimeoutSettingKey: bad})
		putReq := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusBadRequest {
			t.Fatalf("PUT invalid draw_timeout_sec=%q status = %d, want 400", bad, putRec.Code)
		}
		var errBody map[string]string
		if err := json.Unmarshal(putRec.Body.Bytes(), &errBody); err != nil || errBody["error"] == "" {
			t.Fatalf("expected JSON error message for %q, got %s", bad, putRec.Body.String())
		}
	}

	// 3. PUT /api/settings accepts valid draw_timeout_sec and persists it
	body, _ := json.Marshal(map[string]string{probe.DrawTimeoutSettingKey: " 900 "})
	putReq := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT valid draw_timeout_sec status = %d, body = %s", putRec.Code, putRec.Body.String())
	}
	if err := json.Unmarshal(putRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode PUT /api/settings: %v", err)
	}
	if got := payload.Settings[probe.DrawTimeoutSettingKey]; got != "900" {
		t.Fatalf("updated draw_timeout_sec = %q, want %q", got, "900")
	}
}
