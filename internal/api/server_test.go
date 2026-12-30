package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/runner"
	"modellens/internal/scheduler"
	"modellens/internal/store"
)

func newTestServer(t *testing.T) http.Handler {
	return newTestBackend(t).Handler()
}

func newTestBackend(t *testing.T) *Server {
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
	return NewServer(st, client, fpMgr, rn, scheduler.New(st, rn), lg, dir, nil)
}

func TestRecordListIsCompact(t *testing.T) {
	backend := newTestBackend(t)
	large := strings.Repeat("payload", 30000)
	if _, err := backend.store.SaveRecord(store.Record{
		ID: "sample", ExpectedModel: probe.AstraModel, TotalSec: 12, TotalInputTokens: 105, TotalOutputTokens: 23,
		HealthChecks: []store.HealthCheckItem{
			{Key: "params", Status: "ok", Raw: large}, {Key: "cache", Status: "warn"}, {Key: "tools", Status: "bad"},
		},
		AdvancedTests: []store.AdvancedTestItem{
			{Key: "knowledge_cutoff", Status: "ok", ScorePct: 100},
			{Key: "native_audio", Status: "warn", AudioDataURI: "data:audio/wav;base64," + large, Raw: large},
		},
		Samples: []store.FingerprintSample{{Reply: large}}, Pelican2DSVG: large, Pelican3DHTML: large,
	}); err != nil {
		t.Fatal(err)
	}
	if err := backend.store.SaveSchedule(store.Schedule{ID: "plan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.store.CompleteScheduleRun("plan", store.ScheduleRun{RecordID: "sample"}, "done", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := backend.store.DeleteSchedule("plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.store.SaveRecord(store.Record{ID: "manual", Pelican3DError: large}); err != nil {
		t.Fatal(err)
	}
	handler := backend.Handler()
	response := accessRequest(handler, "GET", "/api/records", "", nil)
	var items []store.RecordSummary
	if response.Code != 200 || response.Body.Len() > 4096 || json.Unmarshal(response.Body.Bytes(), &items) != nil || len(items) != 2 {
		t.Fatalf("list: status=%d size=%d rows=%d", response.Code, response.Body.Len(), len(items))
	}
	for _, key := range []string{"pelican2dSvg", "pelican3dHtml", "audioDataURI", "payload"} {
		if strings.Contains(response.Body.String(), key) {
			t.Fatalf("list includes %s", key)
		}
	}
	manual, sample := items[0], items[1]
	if manual.Source != "manual" || manual.Pelican2DStatus != "skipped" || manual.Pelican3DStatus != "bad" || manual.CacheHitPct != -1 ||
		sample.Source != "schedule" || sample.ScheduleID != "plan" || sample.ExpectedModel != probe.AstraModel || sample.CacheHitPct != 0 ||
		sample.HealthOK != 1 || sample.HealthWarn != 1 || sample.HealthBad != 1 || sample.ToolsStatus != "bad" ||
		sample.TotalSec != 12 || sample.TotalInputTokens != 105 || sample.TotalOutputTokens != 23 ||
		sample.Pelican2DStatus != "ok" || sample.Pelican3DStatus != "ok" || len(sample.AdvancedTests) != 2 ||
		sample.AdvancedTests[0].ScorePct != 100 || sample.AdvancedTests[1].Key != "native_audio" || sample.AdvancedTests[1].Status != "warn" {
		t.Fatalf("summaries: %+v", items)
	}
	response = accessRequest(handler, "GET", "/api/records/sample", "", nil)
	var detail store.Record
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &detail) != nil || detail.Pelican2DSVG != large ||
		detail.Pelican3DHTML != large || len(detail.AdvancedTests) != 2 || detail.AdvancedTests[1].AudioDataURI != "data:audio/wav;base64,"+large {
		t.Fatal("missing media in report")
	}
}

func TestBatchDeleteRecords(t *testing.T) {
	backend := newTestBackend(t)
	for _, id := range []string{"one", "two", "keep"} {
		if _, err := backend.store.SaveRecord(store.Record{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	handler := backend.Handler()
	for _, input := range []string{`{}`, `{"ids":[]}`, `{"ids":["one"," "]}`, `{"ids":["one",1]}`, `{"ids":["one"]}{}`} {
		response := accessRequest(handler, "POST", "/api/records/batch-delete", input, nil)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid request %s: %d", input, response.Code)
		}
	}
	response := accessRequest(handler, "POST", "/api/records/batch-delete", `{"ids":["one","two","one","missing"]}`, nil)
	var result struct {
		OK      bool
		Deleted int
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.OK || result.Deleted != 2 {
		t.Fatalf("delete: %s", response.Body.String())
	}
	if items, err := backend.store.ListRecords(10); err != nil || len(items) != 1 || items[0].ID != "keep" {
		t.Fatalf("remaining records: %+v, %v", items, err)
	}
}

func TestAdvancedContextDefault(t *testing.T) {
	backend := newTestBackend(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fmt.Fprint(writer, `{"choices":[{"message":{"content":"{}"}}]}`)
	}))
	defer upstream.Close()
	channel, err := backend.store.CreateChannel(store.Channel{Name: "test", Proto: provider.ProtoOpenAI, BaseURL: upstream.URL, Models: []string{"test"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	handler := backend.Handler()
	payload := fmt.Sprintf(`{"channelId":%q,"model":"test","tests":["multi_needle"]}`, channel.ID)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/advanced-tests", strings.NewReader(payload)))
	var started struct{ RunID string }
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &started) != nil || started.RunID == "" {
		t.Fatalf("start: %s", response.Body.String())
	}
	defer backend.runner.Cancel(started.RunID)
	events := httptest.NewRecorder()
	handler.ServeHTTP(events, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/advanced-tests/"+started.RunID+"/events", nil))
	if !strings.Contains(events.Body.String(), `"contextLen":"256k"`) || !strings.Contains(events.Body.String(), "event: adv_completed") {
		t.Fatalf("missing completed run with default context: %s", events.Body.String())
	}
}

func TestRetrySupersedesActiveDrawing(t *testing.T) {
	backend := newTestBackend(t)
	deadline, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var calls atomic.Int32
	originalCancelled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		call := calls.Add(1)
		text := "speed"
		if call == 2 {
			text = "original"
		} else if call == 3 {
			text = `<svg><circle r="8"/></svg>`
		}
		fmt.Fprintf(writer, `data: {"choices":[{"delta":{"content":%q}}],"usage":{"prompt_tokens":5,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":1}}}`+"\n\n", text)
		writer.(http.Flusher).Flush()
		if call == 2 {
			time.Sleep(100 * time.Millisecond)
			select {
			case <-request.Context().Done():
				close(originalCancelled)
			case <-deadline.Done():
			}
			return
		}
		fmt.Fprint(writer, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	channel, err := backend.store.CreateChannel(store.Channel{Name: "test", Proto: provider.ProtoOpenAI, BaseURL: upstream.URL, Models: []string{"test"}})
	if err != nil {
		t.Fatal(err)
	}
	health := false
	runID, err := backend.runner.Start(runner.AuditRequest{ChannelID: channel.ID, CheckHealth: &health, PelicanMode: "2d"})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.runner.Cancel(runID)
	events, backlog, _, _ := backend.runner.Subscribe(runID)
	defer backend.runner.Unsubscribe(runID, events)
	var recordID string
	var retried bool
	updates := 0
	for {
		var event runner.Event
		if len(backlog) > 0 {
			event, backlog = backlog[0], backlog[1:]
		} else {
			select {
			case <-deadline.Done():
				t.Fatal("no completion after retry")
			case event = <-events:
			}
		}
		switch event.Type {
		case "health_item", "error", "cancelled", "":
			t.Fatalf("unexpected event: %+v", event)
		case "core_ready":
			recordID = event.Payload.(map[string]any)["record"].(store.Record).ID
		case "pelican_progress":
			if retried || event.Payload.(probe.PelicanProgress).Preview != "original" {
				continue
			}
			retried = true
			request := httptest.NewRequestWithContext(deadline, http.MethodPost, "/api/records/"+recordID+"/retry-pelican", strings.NewReader(`{"kind":"2d"}`))
			response := httptest.NewRecorder()
			backend.Handler().ServeHTTP(response, request)
			var saved store.Record
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &saved) != nil || saved.Pelican2DSVG == "" || saved.TotalInputTokens != 15 || saved.TotalOutputTokens != 6 || saved.TotalCachedTokens != 3 {
				t.Fatalf("retry status=%d record=%s", response.Code, response.Body.String())
			}
		case "pelican_update":
			updates++
		case "completed":
			select {
			case <-originalCancelled:
			case <-deadline.Done():
				t.Fatal("original request not cancelled")
			}
			saved := event.Payload.(store.Record)
			if !retried || updates != 1 || calls.Load() != 3 || len(saved.HealthChecks) != 0 || saved.Pelican2DSVG == "" || saved.Pelican2DError != "" || saved.TotalInputTokens != 15 || saved.TotalOutputTokens != 6 || saved.TotalCachedTokens != 3 {
				t.Fatalf("updates=%d requests=%d record=%+v", updates, calls.Load(), saved)
			}
			return
		}
	}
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
