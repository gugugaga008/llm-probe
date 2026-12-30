package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type AdvancedSubCheck struct {
	Label    string `json:"label"`
	Passed   bool   `json:"passed"`
	Detail   string `json:"detail,omitempty"`
	Question string `json:"question,omitempty"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

type AdvancedTestItem struct {
	Key             string             `json:"key"`
	Name            string             `json:"name"`
	Status          string             `json:"status"`
	ScorePct        float64            `json:"scorePct"`
	SecondaryMetric string             `json:"secondaryMetric,omitempty"`
	Summary         string             `json:"summary"`
	Detail          string             `json:"detail"`
	Raw             string             `json:"raw"`
	SubChecks       []AdvancedSubCheck `json:"subChecks,omitempty"`
	AudioDataURI    string             `json:"audioDataURI,omitempty"`
	LatencyMs       int64              `json:"latencyMs"`
	InputTokens     int                `json:"inputTokens"`
	OutputTokens    int                `json:"outputTokens"`
}

type AdvancedRun struct {
	ID                string             `json:"id"`
	ChannelID         string             `json:"channelId"`
	ChannelName       string             `json:"channelName"`
	Brand             string             `json:"brand"`
	Proto             string             `json:"proto"`
	Model             string             `json:"model"`
	Effort            string             `json:"effort"`
	ContextLen        string             `json:"contextLen"`
	SelectedTests     []string           `json:"selectedTests"`
	Items             []AdvancedTestItem `json:"items"`
	TotalInputTokens  int                `json:"totalInputTokens"`
	TotalOutputTokens int                `json:"totalOutputTokens"`
	CreatedAt         string             `json:"createdAt"`
}

type ScheduleTarget struct {
	ChannelID     string `json:"channelId"`
	ChannelName   string `json:"channelName"`
	Model         string `json:"model"`
	ExpectedModel string `json:"expectedModel"`
}

type AlertConfig struct {
	Enabled             bool   `json:"enabled"`
	OnDrift             bool   `json:"onDrift"`
	OnError             bool   `json:"onError"`
	OnBadHealth         bool   `json:"onBadHealth"`
	ConsecutiveFailures int    `json:"consecutiveFailures"`
	Channel             string `json:"channel"`
	URL                 string `json:"url"`
	Secret              string `json:"secret"`
	BotToken            string `json:"botToken"`
	ChatID              string `json:"chatId"`
}

type Schedule struct {
	Targets         []ScheduleTarget `json:"targets"`
	ScheduleMode    string           `json:"scheduleMode"`
	DailyTimes      []string         `json:"dailyTimes"`
	CronExpr        string           `json:"cronExpr"`
	FPForceLow      bool             `json:"fpForceLow"`
	Tokenizer       bool             `json:"tokenizer"`
	CheckTools      bool             `json:"checkTools"`
	AdvancedTests   []string         `json:"advancedTests"`
	ContextLength   string           `json:"contextLength"`
	AlertConfig     AlertConfig      `json:"alertConfig"`
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	ChannelID       string           `json:"channelId"`
	ChannelName     string           `json:"channelName"`
	Brand           string           `json:"brand"`
	Model           string           `json:"model"`
	Effort          string           `json:"effort"`
	IntervalMinutes int              `json:"intervalMinutes"`
	MaxRuns         int              `json:"maxRuns"`
	CompletedRuns   int              `json:"completedRuns"`
	FPRounds        int              `json:"fpRounds"`
	CheckHealth     bool             `json:"checkHealth"`
	Enabled         bool             `json:"enabled"`
	NextRunAt       string           `json:"nextRunAt"`
	LastRunAt       string           `json:"lastRunAt"`
	LastStatus      string           `json:"lastStatus"`
	LastSummary     string           `json:"lastSummary"`
	CreatedAt       string           `json:"createdAt"`
	UpdatedAt       string           `json:"updatedAt"`
}

func (plan *Schedule) UnmarshalJSON(data []byte) error {
	type plain Schedule
	plan.FPForceLow = true
	plan.ScheduleMode = "interval"
	plan.ContextLength = "256k"
	plan.AlertConfig.ConsecutiveFailures = 1
	if err := json.Unmarshal(data, (*plain)(plan)); err != nil {
		return err
	}
	plan.ResolveTargets()
	return nil
}

func (plan *Schedule) ResolveTargets() {
	if len(plan.Targets) == 0 && plan.ChannelID != "" {
		plan.Targets = []ScheduleTarget{{ChannelID: plan.ChannelID, ChannelName: plan.ChannelName, Model: plan.Model}}
	}
}

func (plan Schedule) Exhausted() bool {
	return plan.MaxRuns > 0 && plan.CompletedRuns >= plan.MaxRuns
}

func (plan *Schedule) Reschedule(now time.Time, next string) {
	plan.UpdatedAt = now.Format(time.RFC3339)
	plan.NextRunAt = ""
	if plan.Exhausted() {
		plan.Enabled = false
	}
	if plan.Enabled {
		plan.NextRunAt = next
	}
}

type ScheduleRun struct {
	TargetChannelID   string  `json:"targetChannelId"`
	TargetChannelName string  `json:"targetChannelName"`
	TargetModel       string  `json:"targetModel"`
	ExpectedModel     string  `json:"expectedModel"`
	AdvancedSummary   string  `json:"advancedSummary"`
	Drift             bool    `json:"drift"`
	Baseline          string  `json:"baseline"`
	Failures          int     `json:"failures"`
	AlertSent         bool    `json:"alertSent"`
	AlertError        string  `json:"alertError"`
	ID                string  `json:"id"`
	ScheduleID        string  `json:"scheduleId"`
	RecordID          string  `json:"recordId"`
	Status            string  `json:"status"`
	TTFTText          float64 `json:"ttftText"`
	TPS               float64 `json:"tps"`
	FPStatus          string  `json:"fpStatus"`
	FPMatchModel      string  `json:"fpMatchModel"`
	FPConfidence      float64 `json:"fpConfidence"`
	HealthOK          int     `json:"healthOk"`
	HealthWarn        int     `json:"healthWarn"`
	HealthBad         int     `json:"healthBad"`
	Error             string  `json:"error,omitempty"`
	CreatedAt         string  `json:"createdAt"`
}

func readJSON[Value any](row interface{ Scan(...any) error }) (Value, error) {
	var value Value
	var data []byte
	if err := row.Scan(&data); err != nil {
		return value, err
	}
	err := json.Unmarshal(data, &value)
	return value, err
}

func listJSON[Value any](db interface {
	Query(string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]Value, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []Value{}
	for rows.Next() {
		value, err := readJSON[Value](rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (st *Store) SaveAdvancedRun(run AdvancedRun) error {
	data, err := json.Marshal(run)
	if err != nil {
		return err
	}
	_, err = st.db.Exec(`INSERT INTO advanced_runs(id,created_at,data) VALUES(?,?,?)`, run.ID, run.CreatedAt, string(data))
	return err
}

func (st *Store) ListAdvancedRuns() ([]AdvancedRun, error) {
	return listJSON[AdvancedRun](st.db, `SELECT data FROM advanced_runs ORDER BY created_at DESC,rowid DESC LIMIT 100`)
}

func (st *Store) GetAdvancedRun(id string) (AdvancedRun, error) {
	return readJSON[AdvancedRun](st.db.QueryRow(`SELECT data FROM advanced_runs WHERE id=?`, id))
}

func (st *Store) DeleteAdvancedRun(id string) error {
	_, err := st.db.Exec(`DELETE FROM advanced_runs WHERE id=?`, id)
	return err
}

func (st *Store) ListSchedules() ([]Schedule, error) {
	return listJSON[Schedule](st.db, `SELECT data FROM schedules ORDER BY rowid DESC`)
}

func (st *Store) GetSchedule(id string) (Schedule, error) {
	return readJSON[Schedule](st.db.QueryRow(`SELECT data FROM schedules WHERE id=?`, id))
}

func (st *Store) ListScheduleRuns(id string) ([]ScheduleRun, error) {
	return listJSON[ScheduleRun](st.db, `SELECT CASE WHEN runs.record_id != '' AND records.id IS NULL
		THEN json_set(runs.data, '$.recordId', '') ELSE runs.data END
		FROM schedule_runs AS runs LEFT JOIN records ON records.id = runs.record_id
		WHERE runs.schedule_id=? ORDER BY runs.created_at DESC,runs.rowid DESC LIMIT 100`, id)
}

func (st *Store) SaveSchedule(schedule Schedule) error {
	data, err := json.Marshal(schedule)
	if err != nil {
		return err
	}
	_, err = st.db.Exec(`INSERT INTO schedules(id,data) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data`, schedule.ID, string(data))
	return err
}

func (st *Store) LastTargetRun(id string, target ScheduleTarget) (ScheduleRun, error) {
	return readJSON[ScheduleRun](st.db.QueryRow(`SELECT data FROM schedule_runs WHERE schedule_id=?
		AND json_extract(data,'$.targetChannelId')=? AND json_extract(data,'$.targetModel')=?
		AND json_extract(data,'$.expectedModel')=? ORDER BY created_at DESC,rowid DESC LIMIT 1`,
		id, target.ChannelID, target.Model, target.ExpectedModel))
}

func (st *Store) CompleteScheduleRun(id string, run ScheduleRun, summary string, now time.Time) (Schedule, error) {
	return st.CompleteScheduleRuns(id, []ScheduleRun{run}, summary, now, "")
}

func (st *Store) CompleteScheduleRuns(id string, runs []ScheduleRun, summary string, now time.Time, next string) (Schedule, error) {
	if len(runs) == 0 {
		return Schedule{}, fmt.Errorf("empty schedule run")
	}
	tx, err := st.db.Begin()
	if err != nil {
		return Schedule{}, err
	}
	defer tx.Rollback()
	plan, err := readJSON[Schedule](tx.QueryRow(`SELECT data FROM schedules WHERE id=?`, id))
	if err != nil {
		return Schedule{}, err
	}
	severity := map[string]int{"ok": 1, "warn": 2, "bad": 3, "error": 4}
	plan.LastStatus = runs[0].Status
	for index, run := range runs {
		run.ScheduleID = id
		if run.ID == "" {
			run.ID = fmt.Sprintf("sample_%s_%d_%d", id, now.UnixNano(), index)
		}
		if run.CreatedAt == "" {
			run.CreatedAt = now.Format(time.RFC3339Nano)
		}
		if severity[run.Status] > severity[plan.LastStatus] {
			plan.LastStatus = run.Status
		}
		plan.LastRunAt = run.CreatedAt
		body, err := json.Marshal(run)
		if err != nil {
			return Schedule{}, err
		}
		if _, err = tx.Exec(`INSERT INTO schedule_runs(id,schedule_id,record_id,created_at,data) VALUES(?,?,?,?,?)`, run.ID, id, run.RecordID, run.CreatedAt, string(body)); err != nil {
			return Schedule{}, err
		}
		if run.RecordID != "" {
			if _, err = tx.Exec(`UPDATE records SET schedule_id=? WHERE id=? AND schedule_id=''`, id, run.RecordID); err != nil {
				return Schedule{}, err
			}
		}
	}
	plan.CompletedRuns++
	plan.LastSummary = summary
	if next == "" && (plan.ScheduleMode == "" || plan.ScheduleMode == "interval") {
		next = now.Add(time.Duration(plan.IntervalMinutes) * time.Minute).Format(time.RFC3339)
	}
	plan.Reschedule(now, next)
	data, err := json.Marshal(plan)
	if err != nil {
		return Schedule{}, err
	}
	if err := tx.QueryRow(`UPDATE schedules SET data=? WHERE id=? RETURNING id`, string(data), id).Scan(&plan.ID); err != nil {
		return Schedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return Schedule{}, err
	}
	return plan, nil
}

func (st *Store) DeleteSchedule(id string) error {
	tx, err := st.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`DELETE FROM schedule_runs WHERE schedule_id=?`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM schedules WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
