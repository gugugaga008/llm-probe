package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Channel struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Brand         string            `json:"brand"`
	CustomIcon    string            `json:"customIcon"`
	Proto         string            `json:"proto"` // openai | responses | anthropic
	BaseURL       string            `json:"baseUrl"`
	APIKey        string            `json:"apiKey"`
	KeyAlias      string            `json:"keyAlias"`
	Models        []string          `json:"models"`
	AuthMode      string            `json:"authMode"` // x-api-key | bearer
	TimeoutSec    int               `json:"timeoutSec"`
	CustomHeaders map[string]string `json:"customHeaders"`
	ModelsPath    string            `json:"modelsPath"`
	ChatPath      string            `json:"chatPath"`
	CreatedAt     string            `json:"createdAt"`
	UpdatedAt     string            `json:"updatedAt"`
}

type FingerprintSample struct {
	Index    int    `json:"index"`
	Prompt   string `json:"prompt"`
	Reply    string `json:"reply"`
	Count    int    `json:"count"`
	Expected int    `json:"expected"`
	Lang     string `json:"lang"`
}

type FingerprintCandidate struct {
	Name   string  `json:"name"`
	Family string  `json:"family"`
	Pct    float64 `json:"pct"`
}

type HealthCheckDetail struct {
	Label    string `json:"label"`
	Value    string `json:"value"`
	Expected string `json:"expected,omitempty"`
	Status   string `json:"status,omitempty"`
}

type HealthCheckItem struct {
	Key       string              `json:"key"`
	Name      string              `json:"name"`
	Status    string              `json:"status"`
	Summary   string              `json:"summary"`
	Detail    string              `json:"detail"`
	Details   []HealthCheckDetail `json:"details,omitempty"`
	Raw       string              `json:"raw"`
	LatencyMs int64               `json:"latencyMs"`
}

type Record struct {
	ID                string                 `json:"id"`
	ScheduleID        string                 `json:"scheduleId"`
	ChannelID         string                 `json:"channelId"`
	ChannelName       string                 `json:"channelName"`
	Brand             string                 `json:"brand"`
	CustomIcon        string                 `json:"customIcon"`
	Proto             string                 `json:"proto"`
	BaseURL           string                 `json:"baseUrl"`
	DeclaredModel     string                 `json:"declaredModel"`
	ExpectedModel     string                 `json:"expectedModel"`
	ReturnedModel     string                 `json:"returnedModel"`
	EffortUsed        string                 `json:"effortUsed"`
	TTFTText          float64                `json:"ttftText"`
	TTFTThink         *float64               `json:"ttftThink"`
	ThinkDur          float64                `json:"thinkDur"`
	OutDur            float64                `json:"outDur"`
	TotalSec          float64                `json:"totalSec"`
	TPS               float64                `json:"tps"`
	StreamSmooth      bool                   `json:"streamSmooth"`
	Cadence           []int                  `json:"cadence"`
	FPStatus          string                 `json:"fpStatus"` // ok | bad | warn | skipped
	FPConfidence      float64                `json:"fpConfidence"`
	FPDeclaredPct     float64                `json:"fpDeclaredPct"`
	FPMatchModel      string                 `json:"fpMatchModel"`
	FPMatchFamily     string                 `json:"fpMatchFamily"`
	FPSprite          string                 `json:"fpSprite"`
	FPSeed            string                 `json:"fpSeed"`
	TokenizerOK       bool                   `json:"tokenizerOk"`
	FPVerdict         string                 `json:"fpVerdict"`
	Samples           []FingerprintSample    `json:"samples"`
	Candidates        []FingerprintCandidate `json:"candidates"`
	HealthChecks      []HealthCheckItem      `json:"healthChecks"`
	AdvancedTests     []AdvancedTestItem     `json:"advancedTests,omitempty"`
	ContextLength     string                 `json:"contextLength,omitempty"`
	TotalInputTokens  int                    `json:"totalInputTokens"`
	TotalOutputTokens int                    `json:"totalOutputTokens"`
	TotalCachedTokens int                    `json:"totalCachedTokens"`
	CacheHitPct       float64                `json:"cacheHitPct"`
	CacheSpeedupPct   float64                `json:"cacheSpeedupPct"`
	PelicanMode       string                 `json:"pelicanMode"`
	DrawPromptMode    string                 `json:"drawPromptMode"`
	DrawPromptTitle   string                 `json:"drawPromptTitle"`
	Pelican2DSVG      string                 `json:"pelican2dSvg"`
	Pelican2DTime     float64                `json:"pelican2dTime"`
	Pelican2DNodes    int                    `json:"pelican2dNodes"`
	Pelican2DError    string                 `json:"pelican2dError"`
	Pelican3DHTML     string                 `json:"pelican3dHtml"`
	Pelican3DTime     float64                `json:"pelican3dTime"`
	Pelican3DError    string                 `json:"pelican3dError"`
	CreatedAt         string                 `json:"createdAt"`
}

type DBStats struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"sizeBytes"`
	TodayRuns int    `json:"todayRuns"`
	TotalRuns int    `json:"totalRuns"`
	Channels  int    `json:"channels"`
}

type Store struct {
	db   *sql.DB
	path string
}

func Open(isolatedDir string) (*Store, error) {
	if err := os.MkdirAll(isolatedDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(isolatedDir, "modellens.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	s := &Store{db: db, path: dbPath}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) migrate() error {
	stmts := []string{
		`PRAGMA journal_mode=WAL;`,
		`PRAGMA busy_timeout=5000;`,
		`CREATE TABLE IF NOT EXISTS advanced_runs (
			id TEXT PRIMARY KEY, created_at TEXT NOT NULL, data TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS advanced_by_time ON advanced_runs(created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS schedules (
			id TEXT PRIMARY KEY, data TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schedule_runs (
			id TEXT PRIMARY KEY, schedule_id TEXT NOT NULL, record_id TEXT NOT NULL,
			created_at TEXT NOT NULL, data TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS samples_by_schedule ON schedule_runs(schedule_id,created_at DESC);`,
		`CREATE TABLE IF NOT EXISTS channels (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			brand TEXT NOT NULL DEFAULT 'openai',
			custom_icon TEXT NOT NULL DEFAULT '',
			proto TEXT NOT NULL DEFAULT 'openai',
			base_url TEXT NOT NULL,
			api_key TEXT NOT NULL DEFAULT '',
			key_alias TEXT NOT NULL DEFAULT '',
			models_json TEXT NOT NULL DEFAULT '[]',
			auth_mode TEXT NOT NULL DEFAULT 'x-api-key',
			timeout_sec INTEGER NOT NULL DEFAULT 60,
			custom_headers_json TEXT NOT NULL DEFAULT '{}',
			models_path TEXT NOT NULL DEFAULT '',
			chat_path TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS records (
			id TEXT PRIMARY KEY,
			channel_id TEXT NOT NULL,
			channel_name TEXT NOT NULL,
			brand TEXT NOT NULL,
			custom_icon TEXT NOT NULL DEFAULT '',
			proto TEXT NOT NULL,
			base_url TEXT NOT NULL,
			declared_model TEXT NOT NULL,
			expected_model TEXT NOT NULL DEFAULT '',
			returned_model TEXT NOT NULL DEFAULT '',
			effort_used TEXT NOT NULL DEFAULT 'high',
			ttft_text REAL NOT NULL DEFAULT 0,
			ttft_think REAL,
			think_dur REAL NOT NULL DEFAULT 0,
			out_dur REAL NOT NULL DEFAULT 0,
			total_sec REAL NOT NULL DEFAULT 0,
			tps REAL NOT NULL DEFAULT 0,
			stream_smooth INTEGER NOT NULL DEFAULT 1,
			cadence_json TEXT NOT NULL DEFAULT '[]',
			fp_status TEXT NOT NULL DEFAULT 'ok',
			fp_confidence REAL NOT NULL DEFAULT 0,
			fp_declared_pct REAL NOT NULL DEFAULT 0,
			fp_match_model TEXT NOT NULL DEFAULT '',
			fp_match_family TEXT NOT NULL DEFAULT '',
			fp_sprite TEXT NOT NULL DEFAULT 'openai',
			fp_seed TEXT NOT NULL DEFAULT '',
			tokenizer_ok INTEGER NOT NULL DEFAULT 1,
			fp_verdict TEXT NOT NULL DEFAULT '',
			samples_json TEXT NOT NULL DEFAULT '[]',
			candidates_json TEXT NOT NULL DEFAULT '[]',
			pelican_mode TEXT NOT NULL DEFAULT '',
			draw_prompt_mode TEXT NOT NULL DEFAULT '',
			draw_prompt_title TEXT NOT NULL DEFAULT '',
			pelican_2d_svg TEXT NOT NULL DEFAULT '',
			pelican_2d_time REAL NOT NULL DEFAULT 0,
			pelican_2d_nodes INTEGER NOT NULL DEFAULT 0,
			pelican_2d_error TEXT NOT NULL DEFAULT '',
			pelican_3d_html TEXT NOT NULL DEFAULT '',
			pelican_3d_time REAL NOT NULL DEFAULT 0,
			pelican_3d_error TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	// Idempotent column migrations for existing databases.
	alters := []string{
		`ALTER TABLE records ADD COLUMN pelican_mode TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN pelican_2d_error TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN pelican_3d_error TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN expected_model TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN draw_prompt_mode TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN draw_prompt_title TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN health_checks_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE records ADD COLUMN total_input_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE records ADD COLUMN total_output_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE records ADD COLUMN total_cached_tokens INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE records ADD COLUMN cache_hit_pct REAL NOT NULL DEFAULT -1`,
		`ALTER TABLE records ADD COLUMN cache_speedup_pct REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE records ADD COLUMN advanced_tests_json TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE records ADD COLUMN context_length TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE records ADD COLUMN schedule_id TEXT NOT NULL DEFAULT ''`,
	}
	for _, alt := range alters {
		if _, err := s.db.Exec(alt); err != nil {
			// Ignore duplicate column errors on already-migrated DBs.
			if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
				return err
			}
		}
	}
	_, err := s.db.Exec(`UPDATE records SET schedule_id = runs.schedule_id FROM schedule_runs AS runs
		WHERE records.id = runs.record_id AND records.schedule_id = ''`)
	return err
}

// ---------- Channels CRUD ----------

func (s *Store) ListChannels() ([]Channel, error) {
	rows, err := s.db.Query(`SELECT id,name,brand,custom_icon,proto,base_url,api_key,key_alias,models_json,auth_mode,timeout_sec,custom_headers_json,models_path,chat_path,created_at,updated_at FROM channels ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Channel, 0)
	for rows.Next() {
		var c Channel
		var modelsJSON, headersJSON string
		if err := rows.Scan(&c.ID, &c.Name, &c.Brand, &c.CustomIcon, &c.Proto, &c.BaseURL, &c.APIKey, &c.KeyAlias, &modelsJSON, &c.AuthMode, &c.TimeoutSec, &headersJSON, &c.ModelsPath, &c.ChatPath, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(modelsJSON), &c.Models)
		if c.Models == nil {
			c.Models = []string{}
		}
		_ = json.Unmarshal([]byte(headersJSON), &c.CustomHeaders)
		if c.CustomHeaders == nil {
			c.CustomHeaders = map[string]string{}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) GetChannel(id string) (*Channel, error) {
	var c Channel
	var modelsJSON, headersJSON string
	err := s.db.QueryRow(`SELECT id,name,brand,custom_icon,proto,base_url,api_key,key_alias,models_json,auth_mode,timeout_sec,custom_headers_json,models_path,chat_path,created_at,updated_at FROM channels WHERE id = ?`, id).
		Scan(&c.ID, &c.Name, &c.Brand, &c.CustomIcon, &c.Proto, &c.BaseURL, &c.APIKey, &c.KeyAlias, &modelsJSON, &c.AuthMode, &c.TimeoutSec, &headersJSON, &c.ModelsPath, &c.ChatPath, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(modelsJSON), &c.Models)
	if c.Models == nil {
		c.Models = []string{}
	}
	_ = json.Unmarshal([]byte(headersJSON), &c.CustomHeaders)
	if c.CustomHeaders == nil {
		c.CustomHeaders = map[string]string{}
	}
	return &c, nil
}

func (s *Store) CreateChannel(c Channel) (Channel, error) {
	now := time.Now().Format(time.RFC3339)
	if c.ID == "" {
		c.ID = fmt.Sprintf("ch_%d", time.Now().UnixNano())
	}
	if c.Brand == "" {
		c.Brand = "openai"
	}
	if c.Proto == "" {
		c.Proto = "openai"
	}
	if c.AuthMode == "" {
		c.AuthMode = "x-api-key"
	}
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = 60
	}
	if c.Models == nil {
		c.Models = []string{}
	}
	if c.CustomHeaders == nil {
		c.CustomHeaders = map[string]string{}
	}
	c.CreatedAt = now
	c.UpdatedAt = now

	modelsJSON, _ := json.Marshal(c.Models)
	headersJSON, _ := json.Marshal(c.CustomHeaders)

	_, err := s.db.Exec(`INSERT INTO channels (id,name,brand,custom_icon,proto,base_url,api_key,key_alias,models_json,auth_mode,timeout_sec,custom_headers_json,models_path,chat_path,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		c.ID, c.Name, c.Brand, c.CustomIcon, c.Proto, c.BaseURL, c.APIKey, c.KeyAlias, string(modelsJSON), c.AuthMode, c.TimeoutSec, string(headersJSON), c.ModelsPath, c.ChatPath, c.CreatedAt, c.UpdatedAt)
	return c, err
}

func (s *Store) UpdateChannel(c Channel) (Channel, error) {
	c.UpdatedAt = time.Now().Format(time.RFC3339)
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = 60
	}
	if c.AuthMode == "" {
		c.AuthMode = "x-api-key"
	}
	if c.Models == nil {
		c.Models = []string{}
	}
	if c.CustomHeaders == nil {
		c.CustomHeaders = map[string]string{}
	}
	modelsJSON, _ := json.Marshal(c.Models)
	headersJSON, _ := json.Marshal(c.CustomHeaders)

	res, err := s.db.Exec(`UPDATE channels SET name=?,brand=?,custom_icon=?,proto=?,base_url=?,api_key=?,key_alias=?,models_json=?,auth_mode=?,timeout_sec=?,custom_headers_json=?,models_path=?,chat_path=?,updated_at=? WHERE id=?`,
		c.Name, c.Brand, c.CustomIcon, c.Proto, c.BaseURL, c.APIKey, c.KeyAlias, string(modelsJSON), c.AuthMode, c.TimeoutSec, string(headersJSON), c.ModelsPath, c.ChatPath, c.UpdatedAt, c.ID)
	if err != nil {
		return c, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return c, sql.ErrNoRows
	}
	return c, nil
}

func (s *Store) DeleteChannel(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	plans, err := listJSON[Schedule](tx, `SELECT data FROM schedules WHERE json_extract(data, '$.channelId') = ?
		OR EXISTS (SELECT 1 FROM json_each(data, '$.targets') WHERE json_extract(value, '$.channelId') = ?)`, id, id)
	if err != nil {
		return err
	}
	for _, plan := range plans {
		plan.Targets = slices.DeleteFunc(plan.Targets, func(target ScheduleTarget) bool { return target.ChannelID == id })
		if len(plan.Targets) == 0 {
			if _, err = tx.Exec(`DELETE FROM schedule_runs WHERE schedule_id=?`, plan.ID); err != nil {
				return err
			}
			if _, err = tx.Exec(`DELETE FROM schedules WHERE id=?`, plan.ID); err != nil {
				return err
			}
			continue
		}
		first := plan.Targets[0]
		plan.ChannelID, plan.ChannelName, plan.Model = first.ChannelID, first.ChannelName, first.Model
		if err = tx.QueryRow(`SELECT brand FROM channels WHERE id=?`, first.ChannelID).Scan(&plan.Brand); err != nil {
			return err
		}
		data, err := json.Marshal(plan)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(`UPDATE schedules SET data=? WHERE id=?`, string(data), plan.ID); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`DELETE FROM channels WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- Records CRUD ----------

const recordColumns = `id,schedule_id,channel_id,channel_name,brand,custom_icon,proto,base_url,declared_model,expected_model,returned_model,effort_used,
	ttft_text,ttft_think,think_dur,out_dur,total_sec,tps,stream_smooth,cadence_json,
	fp_status,fp_confidence,fp_declared_pct,fp_match_model,fp_match_family,fp_sprite,fp_seed,tokenizer_ok,fp_verdict,samples_json,candidates_json,
	health_checks_json,advanced_tests_json,context_length,total_input_tokens,total_output_tokens,total_cached_tokens,cache_hit_pct,cache_speedup_pct,
	pelican_mode,draw_prompt_mode,draw_prompt_title,pelican_2d_svg,pelican_2d_time,pelican_2d_nodes,pelican_2d_error,pelican_3d_html,pelican_3d_time,pelican_3d_error,created_at`

func (s *Store) SaveRecord(r Record) (Record, error) {
	if r.ID == "" {
		r.ID = fmt.Sprintf("rec_%d", time.Now().UnixNano())
	}
	if r.CreatedAt == "" {
		r.CreatedAt = time.Now().Format(time.RFC3339)
	}
	if r.Cadence == nil {
		r.Cadence = []int{}
	}
	if r.Samples == nil {
		r.Samples = []FingerprintSample{}
	}
	if r.Candidates == nil {
		r.Candidates = []FingerprintCandidate{}
	}
	if r.HealthChecks == nil {
		r.HealthChecks = []HealthCheckItem{}
	}
	if r.AdvancedTests == nil {
		r.AdvancedTests = []AdvancedTestItem{}
	}
	if len(r.HealthChecks) == 0 && r.CacheHitPct == 0 {
		r.CacheHitPct = -1
	}

	healthJSON, _ := json.Marshal(r.HealthChecks)
	advancedJSON, _ := json.Marshal(r.AdvancedTests)
	cadJSON, _ := json.Marshal(r.Cadence)
	samJSON, _ := json.Marshal(r.Samples)
	candJSON, _ := json.Marshal(r.Candidates)

	smooth := 0
	if r.StreamSmooth {
		smooth = 1
	}
	tokOK := 0
	if r.TokenizerOK {
		tokOK = 1
	}
	var thinkPtr any
	if r.TTFTThink != nil {
		thinkPtr = *r.TTFTThink
	}

	placeholders := strings.Repeat("?,", strings.Count(recordColumns, ",")) + "?"
	_, err := s.db.Exec(`INSERT INTO records (`+recordColumns+`) VALUES (`+placeholders+`)`,
		r.ID, r.ScheduleID, r.ChannelID, r.ChannelName, r.Brand, r.CustomIcon, r.Proto, r.BaseURL, r.DeclaredModel, r.ExpectedModel, r.ReturnedModel, r.EffortUsed,
		r.TTFTText, thinkPtr, r.ThinkDur, r.OutDur, r.TotalSec, r.TPS, smooth, string(cadJSON),
		r.FPStatus, r.FPConfidence, r.FPDeclaredPct, r.FPMatchModel, r.FPMatchFamily, r.FPSprite, r.FPSeed, tokOK, r.FPVerdict,
		string(samJSON), string(candJSON),
		string(healthJSON), string(advancedJSON), r.ContextLength, r.TotalInputTokens, r.TotalOutputTokens, r.TotalCachedTokens, r.CacheHitPct, r.CacheSpeedupPct,
		r.PelicanMode, r.DrawPromptMode, r.DrawPromptTitle, r.Pelican2DSVG, r.Pelican2DTime, r.Pelican2DNodes, r.Pelican2DError, r.Pelican3DHTML, r.Pelican3DTime, r.Pelican3DError, r.CreatedAt)
	return r, err
}

func scanRecord(scanner interface {
	Scan(dest ...any) error
}) (Record, error) {
	var r Record
	var think sql.NullFloat64
	var smooth, tokOK int
	var cadJSON, samJSON, candJSON, healthJSON, advancedJSON string
	err := scanner.Scan(&r.ID, &r.ScheduleID, &r.ChannelID, &r.ChannelName, &r.Brand, &r.CustomIcon, &r.Proto, &r.BaseURL, &r.DeclaredModel, &r.ExpectedModel, &r.ReturnedModel, &r.EffortUsed,
		&r.TTFTText, &think, &r.ThinkDur, &r.OutDur, &r.TotalSec, &r.TPS, &smooth, &cadJSON,
		&r.FPStatus, &r.FPConfidence, &r.FPDeclaredPct, &r.FPMatchModel, &r.FPMatchFamily, &r.FPSprite, &r.FPSeed, &tokOK, &r.FPVerdict,
		&samJSON, &candJSON,
		&healthJSON, &advancedJSON, &r.ContextLength, &r.TotalInputTokens, &r.TotalOutputTokens, &r.TotalCachedTokens, &r.CacheHitPct, &r.CacheSpeedupPct,
		&r.PelicanMode, &r.DrawPromptMode, &r.DrawPromptTitle, &r.Pelican2DSVG, &r.Pelican2DTime, &r.Pelican2DNodes, &r.Pelican2DError, &r.Pelican3DHTML, &r.Pelican3DTime, &r.Pelican3DError, &r.CreatedAt)
	if err != nil {
		return r, err
	}
	if think.Valid {
		v := think.Float64
		r.TTFTThink = &v
	}
	r.StreamSmooth = smooth == 1
	r.TokenizerOK = tokOK == 1
	_ = json.Unmarshal([]byte(healthJSON), &r.HealthChecks)
	if r.HealthChecks == nil {
		r.HealthChecks = []HealthCheckItem{}
	}
	_ = json.Unmarshal([]byte(advancedJSON), &r.AdvancedTests)
	if r.AdvancedTests == nil {
		r.AdvancedTests = []AdvancedTestItem{}
	}
	_ = json.Unmarshal([]byte(cadJSON), &r.Cadence)
	if r.Cadence == nil {
		r.Cadence = []int{}
	}
	_ = json.Unmarshal([]byte(samJSON), &r.Samples)
	if r.Samples == nil {
		r.Samples = []FingerprintSample{}
	}
	_ = json.Unmarshal([]byte(candJSON), &r.Candidates)
	if r.Candidates == nil {
		r.Candidates = []FingerprintCandidate{}
	}
	return r, nil
}

func (s *Store) ListRecords(limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT `+recordColumns+` FROM records ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Record, 0)
	for rows.Next() {
		r, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetRecord(id string) (*Record, error) {
	row := s.db.QueryRow(`SELECT `+recordColumns+` FROM records WHERE id = ?`, id)
	r, err := scanRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *Store) UpdateRecordDrawMeta(id, mode, title string) error {
	_, err := s.db.Exec(`UPDATE records SET draw_prompt_mode = ?, draw_prompt_title = ? WHERE id = ?`, mode, title, id)
	return err
}

func (s *Store) UpdateRecordPelican(id, kind, content string, dur float64, nodes int, errMsg string) (*Record, error) {
	return s.UpdateRecordPelicanUsage(id, kind, content, dur, nodes, errMsg, 0, 0, 0)
}

const incrementTokens = `UPDATE records SET total_input_tokens=total_input_tokens+?, total_output_tokens=total_output_tokens+?, total_cached_tokens=total_cached_tokens+?`

func (s *Store) AddRecordUsage(id string, input, output, cached int) error {
	if input == 0 && output == 0 && cached == 0 {
		return nil
	}
	_, err := s.db.Exec(incrementTokens+` WHERE id = ?`, input, output, cached, id)
	return err
}

func (s *Store) UpdateRecordPelicanUsage(id, kind, content string, dur float64, nodes int, errMsg string, input, output, cached int) (*Record, error) {
	const update = incrementTokens + `, `
	var err error
	switch kind {
	case "2d":
		_, err = s.db.Exec(
			update+`pelican_2d_svg = ?, pelican_2d_time = ?, pelican_2d_nodes = ?, pelican_2d_error = ? WHERE id = ?`,
			input, output, cached, content, dur, nodes, errMsg, id,
		)
	case "3d":
		_, err = s.db.Exec(
			update+`pelican_3d_html = ?, pelican_3d_time = ?, pelican_3d_error = ? WHERE id = ?`,
			input, output, cached, content, dur, errMsg, id,
		)
	default:
		return nil, fmt.Errorf("unknown pelican kind: %s", kind)
	}
	if err != nil {
		return nil, err
	}
	return s.GetRecord(id)
}

func (s *Store) DeleteRecord(id string) error {
	_, err := s.DeleteRecords([]string{id})
	return err
}

func (s *Store) DeleteRecords(ids []string) (int64, error) {
	data, err := json.Marshal(ids)
	if err != nil {
		return 0, err
	}
	result, err := s.db.Exec(`DELETE FROM records WHERE id IN (SELECT value FROM json_each(?))`, string(data))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) ClearRecords() error {
	_, err := s.db.Exec(`DELETE FROM records`)
	return err
}

// ---------- Settings ----------

func (s *Store) GetSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) PutSettings(kv map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for k, v := range kv {
		if _, err := stmt.Exec(k, v); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// ---------- Backup & Stats ----------

func (s *Store) BackupDB(isolatedTargetDir string) (string, error) {
	if err := os.MkdirAll(isolatedTargetDir, 0o755); err != nil {
		return "", err
	}
	// Flush WAL cleanly before copy
	_, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE);`)
	dest := filepath.Join(isolatedTargetDir, fmt.Sprintf("modellens-backup-%s.db", time.Now().Format("20060102-150405")))
	srcFile, err := os.Open(s.path)
	if err != nil {
		return "", err
	}
	defer srcFile.Close()
	dstFile, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	defer dstFile.Close()
	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return "", err
	}
	return dest, nil
}

func (s *Store) Stats() DBStats {
	st := DBStats{Path: s.path}
	if info, err := os.Stat(s.path); err == nil {
		st.SizeBytes = info.Size()
	}
	today := time.Now().Format("2006-01-02")
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM records`).Scan(&st.TotalRuns)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM records WHERE created_at LIKE ?`, today+"%").Scan(&st.TodayRuns)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM channels`).Scan(&st.Channels)
	return st
}
