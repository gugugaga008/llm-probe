package store

import "encoding/json"

type CheckSummary struct {
	Key    string `json:"key"`
	Status string `json:"status"`
}

type AdvancedSummary struct {
	CheckSummary
	ScorePct float64 `json:"scorePct"`
}

type RecordSummary struct {
	ID                string            `json:"id"`
	CreatedAt         string            `json:"createdAt"`
	ScheduleID        string            `json:"scheduleId"`
	Source            string            `json:"source"`
	ChannelID         string            `json:"channelId"`
	ChannelName       string            `json:"channelName"`
	Brand             string            `json:"brand"`
	Proto             string            `json:"proto"`
	DeclaredModel     string            `json:"declaredModel"`
	ExpectedModel     string            `json:"expectedModel"`
	ReturnedModel     string            `json:"returnedModel"`
	EffortUsed        string            `json:"effortUsed"`
	TTFTText          float64           `json:"ttftText"`
	TTFTThink         *float64          `json:"ttftThink"`
	ThinkDur          float64           `json:"thinkDur"`
	OutDur            float64           `json:"outDur"`
	TotalSec          float64           `json:"totalSec"`
	TPS               float64           `json:"tps"`
	StreamSmooth      bool              `json:"streamSmooth"`
	Cadence           []int             `json:"cadence"`
	FPStatus          string            `json:"fpStatus"`
	FPConfidence      float64           `json:"fpConfidence"`
	FPDeclaredPct     float64           `json:"fpDeclaredPct"`
	FPMatchModel      string            `json:"fpMatchModel"`
	FPMatchFamily     string            `json:"fpMatchFamily"`
	FPSeed            string            `json:"fpSeed"`
	FPVerdict         string            `json:"fpVerdict"`
	HealthChecks      []CheckSummary    `json:"healthChecks"`
	HealthOK          int               `json:"healthOk"`
	HealthWarn        int               `json:"healthWarn"`
	HealthBad         int               `json:"healthBad"`
	ToolsStatus       string            `json:"toolsStatus"`
	AdvancedTests     []AdvancedSummary `json:"advancedTests"`
	TotalInputTokens  int               `json:"totalInputTokens"`
	TotalOutputTokens int               `json:"totalOutputTokens"`
	TotalCachedTokens int               `json:"totalCachedTokens"`
	CacheHitPct       float64           `json:"cacheHitPct"`
	CacheSpeedupPct   float64           `json:"cacheSpeedupPct"`
	Pelican2DTime     float64           `json:"pelican2dTime"`
	Pelican3DTime     float64           `json:"pelican3dTime"`
	Pelican2DStatus   string            `json:"pelican2dStatus"`
	Pelican3DStatus   string            `json:"pelican3dStatus"`
}

func (s *Store) ListRecordSummaries(limit int) ([]RecordSummary, error) {
	rows, err := s.db.Query(`SELECT id,created_at,schedule_id,channel_id,channel_name,brand,proto,declared_model,expected_model,returned_model,effort_used,
		ttft_text,ttft_think,think_dur,out_dur,total_sec,tps,stream_smooth,cadence_json,
		fp_status,fp_confidence,fp_declared_pct,fp_match_model,fp_match_family,fp_seed,fp_verdict,
		health_checks_json,advanced_tests_json,total_input_tokens,total_output_tokens,total_cached_tokens,cache_hit_pct,cache_speedup_pct,
		pelican_2d_time,pelican_3d_time,
		CASE WHEN pelican_2d_error != '' THEN 'bad' WHEN pelican_2d_svg != '' THEN 'ok' ELSE 'skipped' END,
		CASE WHEN pelican_3d_error != '' THEN 'bad' WHEN pelican_3d_html != '' THEN 'ok' ELSE 'skipped' END
		FROM records ORDER BY created_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RecordSummary{}
	for rows.Next() {
		var item RecordSummary
		var cadence, health, advanced []byte
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.ScheduleID, &item.ChannelID, &item.ChannelName, &item.Brand, &item.Proto, &item.DeclaredModel, &item.ExpectedModel, &item.ReturnedModel, &item.EffortUsed,
			&item.TTFTText, &item.TTFTThink, &item.ThinkDur, &item.OutDur, &item.TotalSec, &item.TPS, &item.StreamSmooth, &cadence,
			&item.FPStatus, &item.FPConfidence, &item.FPDeclaredPct, &item.FPMatchModel, &item.FPMatchFamily, &item.FPSeed, &item.FPVerdict,
			&health, &advanced, &item.TotalInputTokens, &item.TotalOutputTokens, &item.TotalCachedTokens, &item.CacheHitPct, &item.CacheSpeedupPct,
			&item.Pelican2DTime, &item.Pelican3DTime, &item.Pelican2DStatus, &item.Pelican3DStatus); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cadence, &item.Cadence)
		_ = json.Unmarshal(health, &item.HealthChecks)
		_ = json.Unmarshal(advanced, &item.AdvancedTests)
		if item.HealthChecks == nil {
			item.HealthChecks = []CheckSummary{}
		}
		if item.AdvancedTests == nil {
			item.AdvancedTests = []AdvancedSummary{}
		}
		item.Source = "manual"
		if item.ScheduleID != "" {
			item.Source = "schedule"
		}
		item.ToolsStatus = "skipped"
		for _, check := range item.HealthChecks {
			if check.Key == "tools" {
				item.ToolsStatus = check.Status
			}
			switch check.Status {
			case "ok":
				item.HealthOK++
			case "warn":
				item.HealthWarn++
			case "bad":
				item.HealthBad++
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
