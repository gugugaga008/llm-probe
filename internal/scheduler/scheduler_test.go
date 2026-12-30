package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modellens/internal/logger"
	"modellens/internal/provider"
	"modellens/internal/runner"
	"modellens/internal/store"
)

func newSchedulerFixture(t *testing.T, handler http.Handler) (*Scheduler, *store.Store, store.Channel, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	st, err := store.Open(t.TempDir())
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	channel, err := st.CreateChannel(store.Channel{
		Name: "test", Brand: "openai", Proto: provider.ProtoOpenAI,
		BaseURL: server.URL, Models: []string{"test-model"}, TimeoutSec: 5,
	})
	if err != nil {
		st.Close()
		server.Close()
		t.Fatal(err)
	}
	log, err := logger.New(t.TempDir())
	if err != nil {
		st.Close()
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close(); st.Close(); server.Close() })
	rn := runner.New(st, provider.NewClient(), nil, log)
	return New(st, rn), st, channel, server
}

func TestMultiTargetTrigger(t *testing.T) {
	var calls, alerts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		alerts.Add(1)
		writer.WriteHeader(204)
	}))
	defer server.Close()
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if calls.Add(1)%2 == 1 {
			if body.Model != "first" {
				t.Error("wrong order")
			}
			http.Error(writer, "failure", 503)
			return
		}
		if body.Model != "second" {
			t.Error("wrong order")
		}
		sseHandler(writer, request)
	}))
	plan, err := scheduler.Save("", store.Schedule{Name: "two", Enabled: true, IntervalMinutes: 5, MaxRuns: 2,
		Targets:       []store.ScheduleTarget{{ChannelID: channel.ID, Model: "first"}, {ChannelID: channel.ID, Model: "second", ExpectedModel: "custom"}},
		AdvancedTests: []string{"native_audio", "knowledge_cutoff"}, Effort: "xhigh",
		AlertConfig: store.AlertConfig{Enabled: true, OnError: true, ConsecutiveFailures: 2, Channel: "webhook", URL: server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	for round := 1; round <= 2; round++ {
		if err := scheduler.RunNow(plan.ID); err != nil {
			t.Fatal(err)
		}
		got := waitForSchedule(t, st, plan.ID, func(current store.Schedule) bool { return current.CompletedRuns == round })
		if got.Enabled != (round == 1) || got.LastStatus != "error" {
			t.Fatal(got)
		}
		runs, err := st.ListScheduleRuns(plan.ID)
		if err != nil || len(runs) != round*2 || runs[0].TargetModel != "second" || runs[0].TargetChannelName != channel.Name || runs[1].Status != "error" || runs[1].AlertSent != (round == 2) || runs[0].AlertSent {
			t.Fatalf("runs=%+v err=%v", runs, err)
		}
		record, err := st.GetRecord(runs[0].RecordID)
		if err != nil || record == nil || record.ScheduleID != plan.ID || record.ExpectedModel != "custom" || record.EffortUsed != "xhigh" || len(record.AdvancedTests) != 0 {
			t.Fatalf("record=%+v err=%v", record, err)
		}
	}
	if alerts.Load() != 1 || calls.Load() != 4 {
		t.Fatalf("alerts=%d calls=%d", alerts.Load(), calls.Load())
	}
}

func TestAstraRequestAndLegacyDefaults(t *testing.T) {
	var plan store.Schedule
	if err := json.Unmarshal([]byte(`{"channelId":"legacy","model":"m","fpRounds":2,"intervalMinutes":5}`), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.FPForceLow || plan.ContextLength != "256k" || len(plan.Targets) != 1 || plan.Targets[0].ChannelID != "legacy" || plan.AlertConfig.ConsecutiveFailures != 1 {
		t.Fatal(plan)
	}
	plan.AdvancedTests = []string{"tokenizer", "multi_needle", "knowledge_cutoff", "native_audio"}
	plan.CheckHealth, plan.CheckTools, plan.Tokenizer = true, true, true
	request := auditRequest(plan, store.ScheduleTarget{ExpectedModel: "gpt-6.3-astra"})
	if len(request.AdvancedTests) != 4 || !request.FPForceLow || !request.Tokenizer || !request.CheckTools || !*request.CheckHealth || request.FPRounds != 2 {
		t.Fatal(request)
	}
	if len(auditRequest(plan, plan.Targets[0]).AdvancedTests) != 2 {
		t.Fatal("exclusive tests leaked")
	}
}

func sseHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"model\":\"test-model\",\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
	fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":1,\"total_tokens\":3}}\n\n")
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func createPlan(t *testing.T, scheduler *Scheduler, channel store.Channel, maxRuns int) store.Schedule {
	t.Helper()
	plan, err := scheduler.Save("", store.Schedule{
		Name: "nightly", ChannelID: channel.ID, Model: "test-model", Effort: "low",
		IntervalMinutes: 5, MaxRuns: maxRuns, Enabled: true, CheckHealth: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func waitForSchedule(t *testing.T, st *store.Store, id string, predicate func(store.Schedule) bool) store.Schedule {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		plan, err := st.GetSchedule(id)
		if err == nil && predicate(plan) {
			return plan
		}
		time.Sleep(10 * time.Millisecond)
	}
	plan, err := st.GetSchedule(id)
	t.Fatalf("schedule did not reach expected state: %+v (%v)", plan, err)
	return plan
}

func TestSchedulerCreationAndRunNow(t *testing.T) {
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(sseHandler))
	if scheduler == nil || scheduler.store != st || scheduler.runner == nil || scheduler.running == nil {
		t.Fatalf("invalid scheduler: %+v", scheduler)
	}
	plan := createPlan(t, scheduler, channel, 0)
	if err := scheduler.RunNow(plan.ID); err != nil {
		t.Fatalf("run now: %v", err)
	}
	got := waitForSchedule(t, st, plan.ID, func(p store.Schedule) bool { return p.CompletedRuns == 1 && p.LastStatus != "running" })
	if got.LastStatus != "ok" || got.CompletedRuns != 1 || got.Enabled == false {
		t.Fatalf("unexpected completed plan: %+v", got)
	}
}

func TestSchedulerOverlapPrevention(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-release
		sseHandler(w, r)
	})
	scheduler, st, channel, _ := newSchedulerFixture(t, handler)
	plan := createPlan(t, scheduler, channel, 0)
	if err := scheduler.RunNow(plan.ID); err != nil {
		t.Fatalf("first run now: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first run did not reach endpoint")
	}
	if err := scheduler.RunNow(plan.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("overlap error = %v, want %v", err, ErrBusy)
	}
	close(release)
	waitForSchedule(t, st, plan.ID, func(p store.Schedule) bool { return p.CompletedRuns == 1 && p.LastStatus != "running" })
}

func TestSchedulerMaxRunsAutoDisablesAndPersistsRun(t *testing.T) {
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(sseHandler))
	plan := createPlan(t, scheduler, channel, 1)
	if err := scheduler.RunNow(plan.ID); err != nil {
		t.Fatalf("run now: %v", err)
	}
	got := waitForSchedule(t, st, plan.ID, func(p store.Schedule) bool { return p.CompletedRuns == 1 && p.LastStatus != "running" })
	if got.Enabled {
		t.Fatalf("plan remained enabled after max runs: %+v", got)
	}
	if got.NextRunAt != "" {
		t.Fatalf("exhausted plan has next run: %q", got.NextRunAt)
	}
	runs, err := st.ListScheduleRuns(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ScheduleID != plan.ID || runs[0].Status != "ok" || runs[0].RecordID == "" {
		t.Fatalf("persisted runs: %+v", runs)
	}
	if err := scheduler.RunNow(plan.ID); !errors.Is(err, ErrLimit) {
		t.Fatalf("second run error = %v, want %v", err, ErrLimit)
	}
}

func TestSchedulerScheduleRunPersistence(t *testing.T) {
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(sseHandler))
	plan := createPlan(t, scheduler, channel, 6)
	if err := scheduler.RunNow(plan.ID); err != nil {
		t.Fatal(err)
	}
	var runs []store.ScheduleRun
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		var err error
		runs, err = st.ListScheduleRuns(plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(runs) != 1 {
		t.Fatalf("got %d schedule runs, want 1", len(runs))
	}
	if runs[0].CreatedAt == "" || runs[0].ID == "" || runs[0].Status != "ok" {
		t.Fatalf("incomplete schedule run: %+v", runs[0])
	}
	plans, err := st.ListSchedules()
	if err != nil || len(plans) != 1 {
		t.Fatalf("list schedules: %+v, err=%v", plans, err)
	}
	got := plans[0]
	if got.CompletedRuns != 1 || got.LastStatus != runs[0].Status || got.LastRunAt != runs[0].CreatedAt || got.LastSummary == "" || got.LastSummary == "正在采样" {
		t.Fatalf("visible run %+v has stale summary: %+v", runs[0], got)
	}
}

func TestSchedulerRunContextStops(t *testing.T) {
	scheduler, _, _, _ := newSchedulerFixture(t, http.HandlerFunc(sseHandler))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() { scheduler.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop")
	}
}

func checkFailedRun(t *testing.T, st *store.Store, id, message string) store.ScheduleRun {
	t.Helper()
	plan, err := st.GetSchedule(id)
	if err != nil || plan.CompletedRuns != 1 || plan.LastStatus != "error" || plan.LastSummary == "" {
		t.Fatalf("failed attempt not counted: %+v, err=%v", plan, err)
	}
	runs, err := st.ListScheduleRuns(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("expected one failed attempt: %+v, err=%v", runs, err)
	}
	run := runs[0]
	if run.ID == "" || run.ScheduleID != id || run.CreatedAt == "" || run.RecordID != "" || run.Status != "error" || !strings.Contains(run.Error, message) {
		t.Fatalf("invalid failure record: %+v", run)
	}
	return run
}

func TestSchedulerRecoversInterruptedRunOnce(t *testing.T) {
	for _, scenario := range []struct {
		name, status, summary string
		maxRuns               int
	}{
		{"restart", "running", "正在采样", 6},
		{"already due at limit", "running", "正在采样", 1},
		{"legacy interruption", "error", "上次采样中断", 6},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(sseHandler))
			plan := createPlan(t, scheduler, channel, scenario.maxRuns)
			plan.LastRunAt = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
			plan.LastStatus, plan.LastSummary = scenario.status, scenario.summary
			if scenario.maxRuns == 1 {
				plan.NextRunAt = plan.LastRunAt
			}
			if err := st.SaveSchedule(plan); err != nil {
				t.Fatal(err)
			}
			scheduler.tick()
			scheduler.tick()
			run := checkFailedRun(t, st, plan.ID, "中断")
			if run.CreatedAt != plan.LastRunAt {
				t.Fatalf("attempt time = %s, want %s", run.CreatedAt, plan.LastRunAt)
			}
			got, err := st.GetSchedule(plan.ID)
			if err != nil || got.Enabled != (scenario.maxRuns > 1) || (got.Enabled && got.NextRunAt != plan.NextRunAt) || (!got.Enabled && got.NextRunAt != "") {
				t.Fatalf("unexpected next run: %+v, err=%v", got, err)
			}
		})
	}
}

func TestSchedulerPersistsAuditFailure(t *testing.T) {
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "service unavailable", http.StatusServiceUnavailable)
	}))
	plan := createPlan(t, scheduler, channel, 6)
	if err := scheduler.RunNow(plan.ID); err != nil {
		t.Fatal(err)
	}
	waitForSchedule(t, st, plan.ID, func(plan store.Schedule) bool { return plan.CompletedRuns == 1 })
	checkFailedRun(t, st, plan.ID, "HTTP 503")
}

func TestSchedulerShutdownPersistsActiveRun(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	scheduler, st, channel, _ := newSchedulerFixture(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		close(started)
		select {
		case <-request.Context().Done():
		case <-release:
		}
	}))
	defer close(release)
	plan := createPlan(t, scheduler, channel, 6)
	plan.NextRunAt = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	if err := st.SaveSchedule(plan); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { scheduler.Run(ctx); close(done) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled run did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not cancel the active run")
	}
	checkFailedRun(t, st, plan.ID, "取消")
}
