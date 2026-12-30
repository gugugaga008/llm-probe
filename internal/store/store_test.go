package store

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestStoreCRUDAndBackup(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	// Create channel
	ch, err := st.CreateChannel(Channel{
		Name:    "Test Relay",
		Brand:   "openai",
		Proto:   "responses",
		BaseURL: "https://api.example.com/v1",
		APIKey:  "sk-test-1234567890",
		Models:  []string{"gpt-5.4", "gpt-5.4-mini"},
	})
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}

	list, err := st.ListChannels()
	if err != nil || len(list) != 1 || list[0].ID != ch.ID {
		t.Fatalf("list channels mismatch: %+v err=%v", list, err)
	}

	// Update channel
	ch.Name = "Updated Relay"
	if _, err := st.UpdateChannel(ch); err != nil {
		t.Fatalf("update channel: %v", err)
	}
	gotCh, err := st.GetChannel(ch.ID)
	if err != nil || gotCh == nil || gotCh.Name != "Updated Relay" {
		t.Fatalf("get updated channel: %+v err=%v", gotCh, err)
	}

	// Save & retrieve record
	think := 0.21
	rec, err := st.SaveRecord(Record{
		ChannelID:     ch.ID,
		ChannelName:   ch.Name,
		Brand:         "openai",
		Proto:         "responses",
		BaseURL:       ch.BaseURL,
		DeclaredModel: "gpt-5.4",
		ReturnedModel: "gpt-5.4-2026-03-01",
		EffortUsed:    "high",
		TTFTText:      0.45,
		TTFTThink:     &think,
		TPS:           102.5,
		StreamSmooth:  true,
		Cadence:       []int{4, 6, 8},
		FPStatus:      "ok",
		FPConfidence:  98.2,
		FPDeclaredPct: 98.2,
		FPMatchModel:  "gpt-5.4",
		FPMatchFamily: "GPT",
		TokenizerOK:   true,
		FPVerdict:     "与宣称一致",
		HealthChecks: []HealthCheckItem{
			{Key: "cache", Name: "重复加速", Status: "ok", Summary: "已复用", Detail: "已复用部分背景。", Raw: "cached=80", LatencyMs: 10},
			{Key: "tools", Details: []HealthCheckDetail{{Label: "函数名", Value: "lookup_code", Expected: "lookup_code", Status: "ok"}}},
		},
		TotalInputTokens: 100, TotalOutputTokens: 20, TotalCachedTokens: 80, CacheHitPct: 80, CacheSpeedupPct: 73.2,
		Samples:    []FingerprintSample{{Index: 0, Prompt: "p", Reply: "1 2 3", Count: 3, Expected: 300}},
		Candidates: []FingerprintCandidate{{Name: "gpt-5.4", Family: "GPT", Pct: 98.2}},
	})
	if err != nil {
		t.Fatalf("save record: %v", err)
	}

	recs, err := st.ListRecords(10)
	if err != nil || len(recs) != 1 || recs[0].ID != rec.ID || recs[0].TTFTThink == nil || *recs[0].TTFTThink != 0.21 {
		t.Fatalf("list records mismatch: %+v err=%v", recs, err)
	}

	// Settings
	if got := recs[0]; !reflect.DeepEqual(got.HealthChecks, rec.HealthChecks) || got.TotalInputTokens != 100 || got.TotalOutputTokens != 20 || got.TotalCachedTokens != 80 || got.CacheHitPct != 80 || got.CacheSpeedupPct != 73.2 {
		t.Fatalf("health fields: %+v", got)
	}
	if err := st.PutSettings(map[string]string{"theme": "dark"}); err != nil {
		t.Fatalf("put settings: %v", err)
	}
	settings, err := st.GetSettings()
	if err != nil || settings["theme"] != "dark" {
		t.Fatalf("get settings: %+v err=%v", settings, err)
	}

	// Backup
	backupDir := filepath.Join(t.TempDir(), "ModelLens-Data")
	backupPath, err := st.BackupDB(backupDir)
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}

	// Delete
	if err := st.DeleteRecord(rec.ID); err != nil {
		t.Fatalf("delete record: %v", err)
	}
	if err := st.DeleteChannel(ch.ID); err != nil {
		t.Fatalf("delete channel: %v", err)
	}
}

func TestRecordMigration(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.SaveRecord(Record{ID: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveSchedule(Schedule{ID: "existing"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompleteScheduleRun("existing", ScheduleRun{RecordID: "old", Status: "ok"}, "done", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"schedule_id", "health_checks_json", "total_input_tokens", "total_output_tokens", "total_cached_tokens", "cache_hit_pct", "cache_speedup_pct"} {
		if _, err = st.db.Exec("ALTER TABLE records DROP COLUMN " + col); err != nil {
			t.Fatal(err)
		}
	}
	if err = st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.migrate(); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRecord("old")
	if err != nil || got == nil || got.ScheduleID != "existing" || got.HealthChecks == nil || len(got.HealthChecks) != 0 || got.CacheHitPct != -1 || got.TotalInputTokens != 0 || got.TotalOutputTokens != 0 || got.TotalCachedTokens != 0 || got.CacheSpeedupPct != 0 {
		t.Fatalf("migrated: %+v, %v", got, err)
	}
	if _, err := st.DeleteRecords([]string{"old"}); err != nil {
		t.Fatal(err)
	}
	if runs, err := st.ListScheduleRuns("existing"); err != nil || len(runs) != 1 || runs[0].RecordID != "" || runs[0].Status != "ok" {
		t.Fatalf("timeline after delete: %+v, %v", runs, err)
	}
}

func TestCompleteScheduleRunAtomic(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	plan := Schedule{
		ID: "schedule-1", Enabled: true, MaxRuns: 6, IntervalMinutes: 5,
		LastStatus: "running", LastSummary: "正在采样", LastRunAt: "2026-12-29T00:00:00Z",
		NextRunAt: "2026-12-29T00:05:00Z", UpdatedAt: "2026-12-29T00:00:00Z",
	}
	if err := st.SaveSchedule(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER reject_summary BEFORE UPDATE ON schedules
		BEGIN SELECT RAISE(ABORT, 'summary rejected'); END`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 29, 0, 0, 12, 0, time.UTC)
	run := ScheduleRun{ID: "run-1", Status: "ok"}
	if _, err := st.CompleteScheduleRun(plan.ID, run, "done", now); err == nil || !strings.Contains(err.Error(), "summary rejected") {
		t.Fatalf("expected summary update failure, got %v", err)
	}
	if runs, err := st.ListScheduleRuns(plan.ID); err != nil || len(runs) != 0 {
		t.Fatalf("run visible after rollback: %+v, err=%v", runs, err)
	}
	if got, err := st.GetSchedule(plan.ID); err != nil || !reflect.DeepEqual(got, plan) {
		t.Fatalf("schedule changed after rollback: %+v, err=%v", got, err)
	}

	if _, err := st.db.Exec(`DROP TRIGGER reject_summary`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompleteScheduleRun(plan.ID, run, "done", now); err != nil {
		t.Fatal(err)
	}
	run.ScheduleID, run.CreatedAt = plan.ID, "2026-12-29T00:00:12Z"
	if runs, err := st.ListScheduleRuns(plan.ID); err != nil || len(runs) != 1 || runs[0] != run {
		t.Fatalf("unexpected timeline: %+v, err=%v", runs, err)
	}
	plan.CompletedRuns, plan.LastRunAt, plan.LastStatus, plan.LastSummary = 1, run.CreatedAt, run.Status, "done"
	plan.UpdatedAt, plan.NextRunAt = run.CreatedAt, "2026-12-29T00:05:12Z"
	if plans, err := st.ListSchedules(); err != nil || len(plans) != 1 || !reflect.DeepEqual(plans[0], plan) {
		t.Fatalf("unexpected schedule summary: %+v, err=%v", plans, err)
	}
}

func TestDeleteChannelPreservesOtherTargets(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	plan := Schedule{ID: "shared"}
	for _, name := range []string{"first", "second", "third"} {
		channel, err := st.CreateChannel(Channel{Name: name, Brand: name, BaseURL: "https://example.org"})
		if err != nil {
			t.Fatal(err)
		}
		plan.Targets = append(plan.Targets, ScheduleTarget{ChannelID: channel.ID, ChannelName: name, Model: name})
	}
	plan.ChannelID = plan.Targets[0].ChannelID
	if err := st.SaveSchedule(plan); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompleteScheduleRun(plan.ID, ScheduleRun{Status: "ok"}, "done", time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, target := range []ScheduleTarget{plan.Targets[2], plan.Targets[0]} {
		if err := st.DeleteChannel(target.ChannelID); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.GetSchedule(plan.ID)
	if err != nil || len(got.Targets) != 1 || got.ChannelID != plan.Targets[1].ChannelID || got.Brand != "second" || got.Model != "second" {
		t.Fatal(got, err)
	}
	if runs, err := st.ListScheduleRuns(plan.ID); err != nil || len(runs) != 1 {
		t.Fatal(runs, err)
	}
}

func TestDeleteChannelCleansDependentSchedules(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	channel, err := st.CreateChannel(Channel{Name: "Schedule channel", Brand: "openai", Proto: "openai", BaseURL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	schedule := Schedule{ID: "schedule-1", ChannelID: channel.ID, Name: "dependent"}
	if err := st.SaveSchedule(schedule); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CompleteScheduleRun(schedule.ID, ScheduleRun{Status: "ok"}, "done", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteChannel(channel.ID); err != nil {
		t.Fatalf("delete channel: %v", err)
	}

	schedules, err := st.ListSchedules()
	if err != nil || len(schedules) != 0 {
		t.Fatalf("dependent schedules remain: %+v, err=%v", schedules, err)
	}
	runs, err := st.ListScheduleRuns(schedule.ID)
	if err != nil || len(runs) != 0 {
		t.Fatalf("dependent schedule runs remain: %+v, err=%v", runs, err)
	}
	deleted, err := st.GetChannel(channel.ID)
	if err != nil || deleted != nil {
		t.Fatalf("channel still exists after deletion: %+v, err=%v", deleted, err)
	}
}
