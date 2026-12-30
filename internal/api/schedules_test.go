package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"modellens/internal/store"
)

func TestScheduleEndpoints(t *testing.T) {
	backend := newTestBackend(t)
	handler := backend.Handler()
	call := func(method, path, body string, out any) {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/api/schedules"+path, strings.NewReader(body)))
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), out) != nil {
			t.Fatalf("%d %s", response.Code, response.Body.String())
		}
	}
	var preview struct {
		Valid    bool
		NextRuns []time.Time
		Error    string
	}
	call("POST", "/preview", `{"scheduleMode":"daily","dailyTimes":["19:00","08:00"]}`, &preview)
	if !preview.Valid || len(preview.NextRuns) != 3 || !preview.NextRuns[2].After(preview.NextRuns[1]) {
		t.Fatal(preview)
	}
	call("POST", "/preview", `{"scheduleMode":"cron","cronExpr":"not valid"}`, &preview)
	if preview.Valid || len(preview.NextRuns) != 0 || preview.Error == "" {
		t.Fatal(preview)
	}
	channel, err := backend.store.CreateChannel(store.Channel{Name: "station", BaseURL: "https://example.org"})
	if err != nil {
		t.Fatal(err)
	}
	var plan store.Schedule
	call("POST", "", fmt.Sprintf(`{"channelId":%q,"model":"first","name":"legacy","intervalMinutes":5}`, channel.ID), &plan)
	if !plan.FPForceLow || !plan.CheckHealth || plan.NextRunAt == "" {
		t.Fatal(plan)
	}
	if _, err := backend.store.CompleteScheduleRun(plan.ID, store.ScheduleRun{Status: "ok"}, "previous", time.Now()); err != nil {
		t.Fatal(err)
	}
	var edited store.Schedule
	call("PUT", "/"+plan.ID, fmt.Sprintf(`{"name":"edited","targets":[{"channelId":%q,"model":"second"},{"channelId":%q,"model":"gpt-6.3-astra"}],"scheduleMode":"cron","cronExpr":"0 6 * * *","fpForceLow":false,"fpRounds":3,"checkHealth":false,"checkTools":true,"tokenizer":true,"contextLength":"512k","advancedTests":["native_audio"],"alertConfig":{"enabled":true,"channel":"webhook","onError":true,"url":"https://example.org"}}`, channel.ID, channel.ID), &edited)
	if edited.ID != plan.ID || edited.CreatedAt != plan.CreatedAt || edited.Name != "edited" || edited.CompletedRuns != 1 || edited.LastSummary != "previous" || edited.NextRunAt == plan.NextRunAt || edited.NextRunAt == "" || len(edited.Targets) != 2 || edited.FPForceLow || edited.CheckHealth || !edited.CheckTools || !edited.Tokenizer || !edited.AlertConfig.OnError || edited.Targets[1].ExpectedModel != "gpt-6.3-astra" {
		t.Fatal(edited)
	}
	var runs []store.ScheduleRun
	call("GET", "/"+plan.ID+"/runs", "", &runs)
	if len(runs) != 1 || runs[0].Status != "ok" {
		t.Fatal(runs)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var message struct{ Event, ScheduleName string }
		if json.NewDecoder(request.Body).Decode(&message) != nil || message.Event != "test" || message.ScheduleName != "test plan" {
			t.Error(message)
		}
		writer.WriteHeader(204)
	}))
	defer server.Close()
	var response struct {
		OK      bool
		Message string
	}
	call("POST", "/test-alert", fmt.Sprintf(`{"scheduleName":"test plan","channel":"webhook","url":%q}`, server.URL), &response)
	if !response.OK {
		t.Fatal(response)
	}
	call("POST", "/test-alert", `{"channel":"telegram"}`, &response)
	if response.OK || response.Message == "" {
		t.Fatal(response)
	}
}
