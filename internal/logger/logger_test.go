package logger

import (
	"os"
	"strings"
	"testing"
)

func TestRedactQueryValues(t *testing.T) {
	input := `Post "https://example.test/chat?key=one&api_key=two&token=three&X-Signature=a%2Fb==": failed; retry /v1?TOKEN=four`
	want := `Post "https://example.test/chat?key=****&api_key=****&token=****&X-Signature=****": failed; retry /v1?TOKEN=****`
	if got := Redact(input); got != want {
		t.Fatalf("Redact() = %q, want %q", got, want)
	}
}

func TestRedactAlertCredentials(t *testing.T) {
	for _, endpoint := range []string{"https://api.telegram.org/botprivate/sendMessage", "https://open.feishu.cn/open-apis/bot/v2/hook/private", "https://api.day.app/private", "https://example.org/webhooks/private?token=private"} {
		if strings.Contains(Redact(endpoint), "private") {
			t.Fatal("alert endpoint leaked")
		}
	}
	for _, value := range redactMeta(map[string]any{"botToken": "private", "secret": "private"}) {
		if value != "****" {
			t.Fatal("alert secret leaked")
		}
	}
}

func TestRedactEchoedKey(t *testing.T) {
	const key = "opaque.channel+credential"
	input := "HTTP 401 (POST https://example.test/chat?key=" + key + "): rejected " + key
	if got := Redact(input, key); got != "HTTP 401 (POST https://example.test/chat?key=****): rejected ****" {
		t.Fatalf("unexpected redaction: %q", got)
	}
}

func TestLoggerRedactPersistFilterClear(t *testing.T) {
	dir := t.TempDir()
	lg, err := New(dir)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer lg.Close()

	lg.Info("http", "POST with sk-proj-1234567890abcdef and Bearer secretToken998877", map[string]any{
		"apiKey": "sk-ant-abcdef1234567890",
		"model":  "gpt-5.4",
	})
	lg.Warn("fingerprint", "sample 2 retry", map[string]any{"count": 120})
	lg.Error("draw", "timeout 300s", nil)

	all := lg.Query("", "", "", 50)
	if len(all) != 3 {
		t.Fatalf("expected 3 logs, got %d", len(all))
	}
	if all[0].Level != LevelError {
		t.Fatalf("expected newest-first ERROR, got %s", all[0].Level)
	}

	httpLogs := lg.Query("INFO", "http", "gpt-5.4", 10)
	if len(httpLogs) != 1 {
		t.Fatalf("expected 1 filtered http log, got %d", len(httpLogs))
	}
	if strings.Contains(httpLogs[0].Message, "1234567890abcdef") || strings.Contains(httpLogs[0].Message, "secretToken998877") {
		t.Fatalf("secret leaked in message: %s", httpLogs[0].Message)
	}
	if ak, _ := httpLogs[0].Meta["apiKey"].(string); strings.Contains(ak, "abcdef123456") {
		t.Fatalf("secret leaked in meta: %s", ak)
	}

	raw, err := os.ReadFile(lg.CurrentFilePath())
	if err != nil {
		t.Fatalf("expected daily log file: %v", err)
	}
	if !strings.Contains(string(raw), "sample 2 retry") || strings.Contains(string(raw), "1234567890abcdef") {
		t.Fatalf("unexpected persisted log file content: %s", string(raw))
	}

	if err := lg.Clear(true); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if len(lg.Query("", "", "", 10)) != 0 {
		t.Fatalf("expected 0 entries after clear")
	}
}
