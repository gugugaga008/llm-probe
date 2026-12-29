package store

import (
	"os"
	"path/filepath"
	"testing"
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
		FPVerdict:     "真身一致",
		Samples:       []FingerprintSample{{Index: 0, Prompt: "p", Reply: "1 2 3", Count: 3, Expected: 300}},
		Candidates:    []FingerprintCandidate{{Name: "gpt-5.4", Family: "GPT", Pct: 98.2}},
	})
	if err != nil {
		t.Fatalf("save record: %v", err)
	}

	recs, err := st.ListRecords(10)
	if err != nil || len(recs) != 1 || recs[0].ID != rec.ID || recs[0].TTFTThink == nil || *recs[0].TTFTThink != 0.21 {
		t.Fatalf("list records mismatch: %+v err=%v", recs, err)
	}

	// Settings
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
