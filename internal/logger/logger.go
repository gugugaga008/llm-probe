package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	LevelInfo  = "INFO"
	LevelWarn  = "WARN"
	LevelError = "ERROR"

	maxEntries = 1000
	keepDays   = 14
)

// Entry represents a single structured log record persisted both in memory and daily JSONL files.
type Entry struct {
	ID       int64          `json:"id"`
	Time     string         `json:"time"`
	Level    string         `json:"level"`
	Category string         `json:"category"`
	Message  string         `json:"message"`
	Meta     map[string]any `json:"meta,omitempty"`
}

// Logger writes structured, secret-redacted logs to an in-memory ring buffer and daily rotating JSONL files.
type Logger struct {
	mu      sync.RWMutex
	logDir  string
	entries []Entry
	nextID  int64
	curDay  string
	file    *os.File
}

var (
	alertURLRe   = regexp.MustCompile(`(?i)(api\.telegram\.org/bot|/open-apis/bot/v2/hook/|api\.day\.app/|/webhooks?/)[^?\s"']+`)
	queryValueRe = regexp.MustCompile(`[?&][^?&=#\s"]+=[^&#\s"]+`)
	secretKeyRe  = regexp.MustCompile(`(?i)\b(sk-(?:ant-|proj-)?[A-Za-z0-9_-]{12,}|AIza[0-9A-Za-z_-]{16,}|cr_[A-Za-z0-9_-]{12,}|gsk_[A-Za-z0-9_-]{12,}|xai-[A-Za-z0-9_-]{12,})\b`)
	bearerAuthRe = regexp.MustCompile(`(?i)(Bearer\s+)([^\s"',;]+)`)
)

// Redact masks API keys and bearer tokens so logs never leak sensitive credentials.
func Redact(s string, secrets ...string) string {
	if s == "" {
		return s
	}
	for _, secret := range secrets {
		if secret = strings.TrimSpace(secret); secret != "" {
			s = strings.ReplaceAll(s, secret, "****")
		}
	}
	s = alertURLRe.ReplaceAllString(s, "${1}****")
	s = queryValueRe.ReplaceAllStringFunc(s, func(param string) string {
		name, value, _ := strings.Cut(param, "=")
		suffix := value[len(strings.TrimRight(value, `)':,`)):]
		return name + "=****" + suffix
	})
	s = secretKeyRe.ReplaceAllStringFunc(s, func(m string) string {
		if len(m) <= 10 {
			return "****"
		}
		prefixLen := 3
		if strings.HasPrefix(strings.ToLower(m), "sk-ant-") {
			prefixLen = 7
		} else if strings.HasPrefix(strings.ToLower(m), "sk-proj-") {
			prefixLen = 8
		} else if strings.HasPrefix(m, "AIza") {
			prefixLen = 4
		}
		return m[:prefixLen] + "****" + m[len(m)-4:]
	})
	s = bearerAuthRe.ReplaceAllStringFunc(s, func(m string) string {
		parts := bearerAuthRe.FindStringSubmatch(m)
		if len(parts) < 3 {
			return m
		}
		tok := parts[2]
		if len(tok) <= 8 {
			return parts[1] + "****"
		}
		return parts[1] + tok[:3] + "****" + tok[len(tok)-4:]
	})
	return s
}

func redactMeta(meta map[string]any) map[string]any {
	if len(meta) == 0 {
		return nil
	}
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		lowK := strings.ToLower(k)
		if strings.Contains(lowK, "apikey") || strings.Contains(lowK, "api_key") || lowK == "authorization" || lowK == "secret" || lowK == "bottoken" || lowK == "bot_token" {
			if s, ok := v.(string); ok && s != "" {
				out[k] = "****"
				continue
			}
		}
		switch tv := v.(type) {
		case string:
			out[k] = Redact(tv)
		case error:
			if tv != nil {
				out[k] = Redact(tv.Error())
			}
		default:
			out[k] = v
		}
	}
	return out
}

func New(isolatedDir string) (*Logger, error) {
	logDir := filepath.Join(isolatedDir, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return nil, err
	}
	l := &Logger{
		logDir:  logDir,
		entries: make([]Entry, 0, 256),
		nextID:  1,
	}
	l.pruneOldLogs()
	return l, nil
}

func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}

func (l *Logger) LogDir() string {
	if l == nil {
		return ""
	}
	return l.logDir
}

func (l *Logger) CurrentFilePath() string {
	if l == nil {
		return ""
	}
	day := time.Now().Format("2006-01-02")
	return filepath.Join(l.logDir, fmt.Sprintf("modellens-%s.log", day))
}

func (l *Logger) ensureFileLocked(day string) *os.File {
	if l.file != nil && l.curDay == day {
		return l.file
	}
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	p := filepath.Join(l.logDir, fmt.Sprintf("modellens-%s.log", day))
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	l.curDay = day
	l.file = f
	return f
}

func (l *Logger) pruneOldLogs() {
	entries, err := os.ReadDir(l.logDir)
	if err != nil {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -keepDays)
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if !strings.HasPrefix(name, "modellens-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		dateStr := strings.TrimSuffix(strings.TrimPrefix(name, "modellens-"), ".log")
		if t, err := time.Parse("2006-01-02", dateStr); err == nil && t.Before(cutoff) {
			_ = os.Remove(filepath.Join(l.logDir, name))
		}
	}
}

func (l *Logger) Log(level, category, msg string, meta map[string]any) {
	if l == nil {
		return
	}
	now := time.Now()
	day := now.Format("2006-01-02")
	e := Entry{
		Time:     now.Format("2006-01-02 15:04:05.000"),
		Level:    strings.ToUpper(strings.TrimSpace(level)),
		Category: strings.ToLower(strings.TrimSpace(category)),
		Message:  Redact(msg),
		Meta:     redactMeta(meta),
	}
	if e.Level == "" {
		e.Level = LevelInfo
	}
	if e.Category == "" {
		e.Category = "system"
	}

	l.mu.Lock()
	e.ID = l.nextID
	l.nextID++
	if len(l.entries) >= maxEntries {
		copy(l.entries, l.entries[1:])
		l.entries[len(l.entries)-1] = e
	} else {
		l.entries = append(l.entries, e)
	}
	if f := l.ensureFileLocked(day); f != nil {
		if b, err := json.Marshal(e); err == nil {
			_, _ = f.Write(append(b, '\n'))
		}
	}
	l.mu.Unlock()
}

func (l *Logger) Info(category, msg string, meta map[string]any) {
	l.Log(LevelInfo, category, msg, meta)
}

func (l *Logger) Warn(category, msg string, meta map[string]any) {
	l.Log(LevelWarn, category, msg, meta)
}

func (l *Logger) Error(category, msg string, meta map[string]any) {
	l.Log(LevelError, category, msg, meta)
}

// Query returns matching entries ordered newest-first.
func (l *Logger) Query(level, category, q string, limit int) []Entry {
	if l == nil {
		return []Entry{}
	}
	if limit <= 0 || limit > maxEntries {
		limit = 200
	}
	lv := strings.ToUpper(strings.TrimSpace(level))
	cat := strings.ToLower(strings.TrimSpace(category))
	kw := strings.ToLower(strings.TrimSpace(q))

	l.mu.RLock()
	defer l.mu.RUnlock()

	out := make([]Entry, 0, min(limit, len(l.entries)))
	for i := len(l.entries) - 1; i >= 0; i-- {
		e := l.entries[i]
		if lv != "" && lv != "ALL" && e.Level != lv {
			continue
		}
		if cat != "" && cat != "all" && e.Category != cat {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(e.Message + " " + e.Category)
			if !strings.Contains(hay, kw) && len(e.Meta) > 0 {
				if b, err := json.Marshal(e.Meta); err == nil {
					hay += " " + strings.ToLower(string(b))
				}
			}
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, e)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// Categories returns distinct categories currently in the ring buffer.
func (l *Logger) Categories() []string {
	if l == nil {
		return []string{}
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	seen := map[string]bool{}
	for _, e := range l.entries {
		seen[e.Category] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Clear empties the in-memory ring buffer and optionally truncates today's log file.
func (l *Logger) Clear(truncateFile bool) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = l.entries[:0]
	if truncateFile {
		if l.file != nil {
			_ = l.file.Close()
			l.file = nil
		}
		p := filepath.Join(l.logDir, fmt.Sprintf("modellens-%s.log", time.Now().Format("2006-01-02")))
		if err := os.WriteFile(p, nil, 0o644); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
