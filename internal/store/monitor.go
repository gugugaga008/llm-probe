package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type AdvancedSubCheck struct {
	Label  string `json:"label"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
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

type Schedule struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	ChannelID       string `json:"channelId"`
	ChannelName     string `json:"channelName"`
	Brand           string `json:"brand"`
	Model           string `json:"model"`
	Effort          string `json:"effort"`
	IntervalMinutes int    `json:"intervalMinutes"`
	MaxRuns         int    `json:"maxRuns"`
	CompletedRuns   int    `json:"completedRuns"`
	FPRounds        int    `json:"fpRounds"`
	CheckHealth     bool   `json:"checkHealth"`
	Enabled         bool   `json:"enabled"`
	NextRunAt       string `json:"nextRunAt"`
	LastRunAt       string `json:"lastRunAt"`
	LastStatus      string `json:"lastStatus"`
	LastSummary     string `json:"lastSummary"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt"`
}

type ScheduleRun struct {
	ID           string  `json:"id"`
	ScheduleID   string  `json:"scheduleId"`
	RecordID     string  `json:"recordId"`
	Status       string  `json:"status"`
	TTFTText     float64 `json:"ttftText"`
	TPS          float64 `json:"tps"`
	FPStatus     string  `json:"fpStatus"`
	FPMatchModel string  `json:"fpMatchModel"`
	FPConfidence float64 `json:"fpConfidence"`
	HealthOK     int     `json:"healthOk"`
	HealthWarn   int     `json:"healthWarn"`
	HealthBad    int     `json:"healthBad"`
	Error        string  `json:"error,omitempty"`
	CreatedAt    string  `json:"createdAt"`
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

func listJSON[Value any](db *sql.DB, query string, args ...any) ([]Value, error) {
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
	return listJSON[ScheduleRun](st.db, `SELECT data FROM schedule_runs WHERE schedule_id=? ORDER BY created_at DESC,rowid DESC LIMIT 100`, id)
}

func (st *Store) SaveSchedule(schedule Schedule, sample *ScheduleRun) error {
	data, err := json.Marshal(schedule)
	if err != nil {
		return err
	}
	tx, err := st.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`INSERT INTO schedules(id,data) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data`, schedule.ID, string(data)); err != nil {
		return err
	}
	if sample != nil {
		run := *sample
		run.ScheduleID = schedule.ID
		now := time.Now().UTC()
		if run.ID == "" {
			run.ID = fmt.Sprintf("sample_%s_%d", schedule.ID, now.UnixNano())
		}
		if run.CreatedAt == "" {
			run.CreatedAt = now.Format(time.RFC3339Nano)
		}
		body, err := json.Marshal(run)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`INSERT INTO schedule_runs(id,schedule_id,record_id,created_at,data) VALUES(?,?,?,?,?)`, run.ID, run.ScheduleID, run.RecordID, run.CreatedAt, string(body)); err != nil {
			return err
		}
	}
	return tx.Commit()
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
