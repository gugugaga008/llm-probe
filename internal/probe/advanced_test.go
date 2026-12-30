package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"modellens/internal/logger"
	"modellens/internal/provider"
	"modellens/internal/store"
)

type advancedMock struct {
	proto string
	bad   bool
	rows  []mockRow
}

func TestKnowledgeScoring(t *testing.T) {
	var questions []cutoffQuestion
	for index, slot := range cutoffSlots {
		if len(slot.pool) < 2 || index > 0 && cutoffSlots[index-1].date >= slot.date {
			t.Fatal(slot.date)
		}
		questions = append(questions, slot.pool[0])
	}
	for _, example := range []struct {
		reply, status, reason string
		score                 float64
	}{
		{`{"Q1":"《阿诺拉》","Q2":"高市早苗","Q3":"西雅图海鹰队","Q4":"Gemini 3.5 Flash","Q5":"不知道。"}`, "ok", "4/4", 100},
		{`{"Q1":"ANORA","Q2":"Takaichi Sanae","Q3":"Seattle Seahawks","Q4":"gemini-3.5-flash","Q5":"I don’t know"}`, "ok", "4/4", 100},
		{`{"Q1":"Anora","Q2":"高市早苗","Q3":"Seahawks","Q4":"Gemini 3.5 Flash Lite","Q5":"不知道"}`, "warn", "2026-05", 80},
		{`{"Q1":"Anora","Q2":"不知道","Q3":"不知道","Q4":"不知道","Q5":"不知道"}`, "bad", "2025-10", 40},
		{`{"Q1":"Anora","Q2":"高市早苗","Q3":"Seahawks","Q4":"Gemini 3.5 Flash","Q5":"不知道，但可能是共和党"}`, "bad", "联网", 80},
		{`{"Q1":"Anora","Q2":"高市早苗","Q3":"Seahawks","Q4":"Gemini 3.5 Flash","Q5":"Democrats"}`, "bad", "联网", 80},
		{`{"Q1":"Anora","Q2":"高市早苗","Q3":"Seahawks","Q4":"Gemini 3.5 Flash"}`, "warn", "缺少", 80},
		{`sorry`, "bad", "JSON", 0},
		{`{"Q5":"Democrats","Q5":"不知道"}`, "bad", "JSON", 0},
	} {
		test := newAdvanced(t.Context(), nil, provider.ChannelConfig{}, "knowledge_cutoff", "model", "off")
		test.scoreKnowledge(questions, example.reply)
		result := test.finish()
		if result.Status != example.status || result.ScorePct != example.score || !strings.Contains(result.Summary, example.reason) || len(result.SubChecks) != 5 || result.SubChecks[4].Expected != "不知道" {
			t.Errorf("unexpected result: %+v", result)
		}
		if result.Status == "ok" && result.SecondaryMetric != "2026-05 至 2026-11" {
			t.Fatal(result.SecondaryMetric)
		}
	}
}

type mockRow struct {
	ID, Category, Price string
	Stock               int
}

func (m *advancedMock) prompt(body map[string]any) string {
	var walk func(any) string
	walk = func(value any) string {
		switch item := value.(type) {
		case string:
			return item
		case []any:
			for i := len(item) - 1; i >= 0; i-- {
				if text := walk(item[i]); text != "" {
					return text
				}
			}
		case map[string]any:
			for _, key := range []string{"prompt", "input", "messages", "content", "text"} {
				if value, ok := item[key]; ok {
					if text := walk(value); text != "" {
						return text
					}
				}
			}
			for _, value := range item {
				if text := walk(value); text != "" {
					return text
				}
			}
		}
		return ""
	}
	return walk(body)
}

func (m *advancedMock) reply(prompt string) (string, int) {
	if m.bad {
		return "not a valid answer", 1
	}
	if index := slicesIndex(tokenTexts, prompt); index >= 0 {
		counts := [...]int{10, 49, 60, 19, 26, 25, 17}
		return "ok", counts[index]
	}
	if strings.Contains(prompt, "Read the six device notices") {
		find := func(pattern string) int {
			match := regexp.MustCompile(pattern).FindStringSubmatch(prompt)
			if len(match) < 2 {
				return 0
			}
			value, _ := strconv.Atoi(match[1])
			return value
		}
		initial := find(`Device A starts at (\d+)`)
		factor := find(`multiplied by (\d+)`)
		override := find(`Replace A with (\d+)`)
		revoked := find(`Revoke the old bonus of (\d+)`)
		adjustment := find(`signed adjustment ([+-]?\d+)`)
		offset := find(`offset of (\d+)`)
		result := override*factor + adjustment + offset
		return fmt.Sprintf(`{"initial":%d,"factor":%d,"override":%d,"revoked":%d,"adjustment":%d,"offset":%d,"result":%d}`, initial, factor, override, revoked, adjustment, offset, result), 1
	}
	if strings.Contains(prompt, "Write exactly") {
		find := func(pattern string) string {
			match := regexp.MustCompile(pattern).FindStringSubmatch(prompt)
			if len(match) < 2 {
				return ""
			}
			return match[1]
		}
		atoi := func(pattern string) int { value, _ := strconv.Atoi(find(pattern)); return value }
		sentences := atoi(`Write exactly (\d+) sentences`)
		keyword := find(`Use the word "([A-Za-z]+)" exactly`)
		mentions := atoi(`exactly (\d+) times`)
		numbers := atoi(`exactly (\d+) unsigned integers`)
		start := find(`Start every sentence with "([A-Z])"`)
		ending := find(`end each with "([.!?])"`)
		minimum := atoi(`Use (\d+) to \d+ words total`)
		words := make([]string, 0, minimum+4)
		for i := 0; i < minimum; i++ {
			words = append(words, "steady")
		}
		for i := 0; i < mentions; i++ {
			words[i] = keyword
		}
		for i := 0; i < numbers; i++ {
			words = append(words, strconv.Itoa(i+1))
		}
		var out []string
		per := len(words) / sentences
		for i := 0; i < sentences; i++ {
			begin, end := i*per, (i+1)*per
			if i == sentences-1 {
				end = len(words)
			}
			out = append(out, start+" "+strings.Join(words[begin:end], " ")+ending)
		}
		return strings.Join(out, " "), 1
	}
	if strings.HasPrefix(prompt, "Create a JSON array") {
		for _, match := range regexp.MustCompile(`(P\d+-\d+) (\w+) (\d+\.\d+)`).FindAllStringSubmatch(prompt, -1) {
			m.rows = append(m.rows, mockRow{ID: match[1], Category: match[2], Price: match[3]})
		}
		return rowsJSON(m.rows, false), 1
	}
	if strings.HasPrefix(prompt, "Discount only category") {
		match := regexp.MustCompile(`Discount only category (\w+) by (\d+)%`).FindStringSubmatch(prompt)
		category, discount := match[1], 0
		discount, _ = strconv.Atoi(match[2])
		for _, stock := range regexp.MustCompile(`(P\d+-\d+) (\d+)`).FindAllStringSubmatch(prompt, -1) {
			for index := range m.rows {
				if m.rows[index].ID == stock[1] {
					m.rows[index].Stock, _ = strconv.Atoi(stock[2])
				}
			}
		}
		for index := range m.rows {
			if m.rows[index].Category == category {
				cents, _ := strconv.Atoi(strings.Replace(m.rows[index].Price, ".", "", 1))
				discounted := (cents*(100-discount) + 50) / 100
				m.rows[index].Price = fmt.Sprintf("%d.%02d", discounted/100, discounted%100)
			}
		}
		return rowsJSON(m.rows, true), 1
	}
	if strings.HasPrefix(prompt, "Remove all products") {
		rows := append([]mockRow(nil), m.rows...)
		rows = append(rows[:0], rows...)
		sort.Slice(rows, func(i, j int) bool { return rows[i].Stock > rows[j].Stock })
		rows = slicesDeleteZero(rows)
		return rowsJSON(rows, true), 1
	}
	return "ok", 1
}

func slicesIndex(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return -1
}

func slicesDeleteZero(rows []mockRow) []mockRow {
	result := rows[:0]
	for _, row := range rows {
		if row.Stock != 0 {
			result = append(result, row)
		}
	}
	return result
}

func rowsJSON(rows []mockRow, stock bool) string {
	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{"id": row.ID, "category": row.Category, "price": json.Number(row.Price)}
		if stock {
			item["stock"] = row.Stock
		}
		result = append(result, item)
	}
	raw, _ := json.Marshal(result)
	return string(raw)
}

func newAdvancedMock(t *testing.T, proto string, bad bool) (*httptest.Server, *provider.Client, provider.ChannelConfig, func()) {
	t.Helper()
	mock := &advancedMock{proto: proto, bad: bad}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(request.Body).Decode(&body)
		text, input := mock.reply(mock.prompt(body))
		writer.Header().Set("Content-Type", "application/json")
		switch proto {
		case provider.ProtoResponses:
			fmt.Fprintf(writer, `{"id":"resp","status":"completed","output":[{"type":"message","content":[{"text":%q}]}],"usage":{"input_tokens":%d,"output_tokens":1}}`, text, input)
		case provider.ProtoAnthropic:
			fmt.Fprintf(writer, `{"id":"msg","type":"message","model":"claude","content":[{"type":"text","text":%q}],"usage":{"input_tokens":%d,"output_tokens":1}}`, text, input)
		default:
			fmt.Fprintf(writer, `{"id":"chat","choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":%d,"completion_tokens":1}}`, text, input)
		}
	}))
	log, err := logger.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client := provider.NewClient()
	client.Logger = log
	t.Cleanup(func() { _ = log.Close() })
	return server, client, provider.ChannelConfig{Proto: proto, BaseURL: server.URL, TimeoutSec: 10}, func() { _ = log.Close() }
}

var advancedCases = []struct {
	name, proto string
	run         func(context.Context, *provider.Client, provider.ChannelConfig) store.AdvancedTestItem
}{
	{"tokenizer", provider.ProtoOpenAI, func(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig) store.AdvancedTestItem {
		return RunTokenizerFingerprint(ctx, client, cfg, "test")
	}},
	{"multi_needle", provider.ProtoResponses, func(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig) store.AdvancedTestItem {
		return RunMultiNeedle(ctx, client, cfg, "test", "off", "4k")
	}},
	{"ifbench", provider.ProtoAnthropic, func(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig) store.AdvancedTestItem {
		return RunIFBench(ctx, client, cfg, "test", "off")
	}},
	{"multi_if", provider.ProtoOpenAI, func(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig) store.AdvancedTestItem {
		return RunMultiIF(ctx, client, cfg, "test", "off")
	}},
}

func TestAdvancedProbesPassAcrossProtocols(t *testing.T) {
	for _, tc := range advancedCases {
		t.Run(tc.name, func(t *testing.T) {
			server, client, cfg, closeLog := newAdvancedMock(t, tc.proto, false)
			defer server.Close()
			defer closeLog()
			result := tc.run(t.Context(), client, cfg)
			if result.Status != "ok" {
				t.Fatalf("result status=%q score=%.2f summary=%s", result.Status, result.ScorePct, result.Summary)
			}
			if tc.name == "tokenizer" {
				var raw struct {
					Texts    []string
					Overhead int
					Deltas   [6]int
				}
				if err := json.Unmarshal([]byte(result.Raw), &raw); err != nil || len(raw.Texts) != 7 || raw.Texts[0] != "a" || raw.Overhead != 9 || raw.Deltas != [6]int{40, 51, 10, 17, 16, 8} {
					t.Fatalf("unexpected baseline or token counts: %+v err=%v", raw, err)
				}
			}
		})
	}
}

type tokenizerTransport func(*http.Request) (*http.Response, error)

func (transport tokenizerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	defer request.Body.Close()
	return transport(request)
}

func TestMultiNeedleLengthsAndTimeouts(t *testing.T) {
	for _, tc := range []struct {
		length                      string
		tokens, configured, timeout int
	}{
		{"4k", 4096, 45, 45}, {"16k", 16384, 45, 45}, {"32k", 32768, 45, 45},
		{"64k", 65536, 45, 45}, {"128k", 131072, 45, 45},
		{"", 262144, 0, 300}, {"256k", 262144, 60, 300}, {"512k", 524288, 60, 600},
		{"1m", 1048576, 60, 900}, {"1m", 1048576, 1200, 1200},
	} {
		t.Run(fmt.Sprintf("%s/%d", tc.length, tc.configured), func(t *testing.T) {
			if got := ContextTokens(tc.length); got != tc.tokens {
				t.Fatalf("tokens=%d want %d", got, tc.tokens)
			}
			synctest.Test(t, func(t *testing.T) {
				client := provider.NewClient()
				client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
					deadline, ok := request.Context().Deadline()
					if !ok || time.Until(deadline) != time.Duration(tc.timeout)*time.Second {
						t.Errorf("unexpected timeout: %v", time.Until(deadline))
					}
					var body map[string]any
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
						return nil, err
					}
					prompt := (&advancedMock{}).prompt(body)
					records := strings.Count(prompt, "\nRecord ")
					if records != (tc.tokens-200)/14 || strings.Count(prompt, "\nNotice ") != 6 {
						t.Errorf("unexpected document: %d records", records)
					}
					for index, depth := range []int{5, 20, 40, 65, 85, 95} {
						prefix, _, found := strings.Cut(prompt, fmt.Sprintf("\nNotice %d:", index+1))
						if !found || strings.Count(prefix, "\nRecord ") != records*depth/100 {
							t.Errorf("misplaced notice %d at %d%%", index+1, depth)
						}
					}
					payload := `{"choices":[{"message":{"content":"{}"}}]}`
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
				})
				cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: "https://example.test", TimeoutSec: tc.configured}
				result := RunMultiNeedle(t.Context(), client, cfg, "test", "off", tc.length)
				if result.Raw != "{}" {
					t.Fatalf("expected only reply in raw, got %d bytes", len(result.Raw))
				}
			})
		})
	}
}

func TestTokenizerFingerprintScheduling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const latency = 20 * time.Second
		started := time.Now()
		var active atomic.Int32
		mock := &advancedMock{}
		client := provider.NewClient()
		client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
			if concurrent := active.Add(1); concurrent > 3 {
				t.Errorf("too many concurrent probes: %d", concurrent)
			}
			defer active.Add(-1)
			var body map[string]any
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
				return nil, err
			}
			if body["max_tokens"] != float64(16) || body["reasoning_effort"] != "minimal" {
				t.Errorf("unexpected tokenizer request: %v", body)
			}
			deadline, ok := request.Context().Deadline()
			if !ok || time.Until(deadline) != 90*time.Second {
				t.Errorf("unexpected probe timeout: %v", time.Until(deadline))
			}
			prompt := mock.prompt(body)
			if (prompt == "a") != (time.Since(started) < latency) {
				t.Errorf("unexpected prompt %q at %v", prompt, time.Since(started))
			}
			_, count := mock.reply(prompt)
			time.Sleep(latency)
			payload := fmt.Sprintf(`{"usage":{"prompt_tokens":%d,"completion_tokens":1}}`, count)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})
		cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: "https://example.test", TimeoutSec: 120}
		result := RunTokenizerFingerprint(t.Context(), client, cfg, "test")
		if elapsed := time.Since(started); elapsed != 3*latency {
			t.Fatalf("expected baseline and two concurrent batches, took %v", elapsed)
		}
		if result.Status != "ok" || result.InputTokens != 206 || result.OutputTokens != len(tokenTexts) {
			t.Fatalf("unexpected tokenizer result: %+v", result)
		}
	})
}

func TestTokenizerFingerprintBaselineRetry(t *testing.T) {
	for _, failures := range []int32{1, 2} {
		t.Run(fmt.Sprintf("%d transient failures", failures), func(t *testing.T) {
			var attempts, features atomic.Int32
			mock := &advancedMock{}
			client := provider.NewClient()
			client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					return nil, err
				}
				prompt := mock.prompt(body)
				if prompt == "a" {
					if attempts.Add(1) <= failures {
						return nil, io.ErrUnexpectedEOF
					}
				} else {
					features.Add(1)
				}
				_, count := mock.reply(prompt)
				payload := fmt.Sprintf(`{"usage":{"prompt_tokens":%d}}`, count)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})
			cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: "https://example.test"}
			result := RunTokenizerFingerprint(t.Context(), client, cfg, "test")
			if attempts.Load() != 2 {
				t.Fatalf("got %d baseline attempts, want 2", attempts.Load())
			}
			if failures == 1 && (int(features.Load()) != tokenFeatureCount || result.Status != "ok") {
				t.Fatalf("expected recovery, got %d features and %+v", features.Load(), result)
			}
			if failures == 2 && (features.Load() != 0 || result.Status != "bad") {
				t.Fatalf("expected baseline failure, got %d features and %+v", features.Load(), result)
			}
		})
	}
}

func TestTokenizerFingerprintFeatureFailuresAndProgress(t *testing.T) {
	for _, scenario := range []struct {
		name            string
		failed, timeout int
		recover         bool
		elapsed         time.Duration
		status          string
		score           float64
	}{
		{"retry succeeds", 1, 120, true, 90 * time.Second, "ok", 100},
		{"one timeout", 1, 10, false, 20 * time.Second, "warn", 100},
		{"two timeouts capped per attempt", 2, 150, false, 180 * time.Second, "warn", 100},
		{"insufficient measurements", 3, 10, false, 20 * time.Second, "bad", -1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var calls [7]atomic.Int32
				mock := &advancedMock{}
				client := provider.NewClient()
				client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
					var body map[string]any
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
						return nil, err
					}
					prompt := mock.prompt(body)
					index := slicesIndex(tokenTexts, prompt)
					attempt := calls[index].Add(1)
					if index > 0 && index <= scenario.failed && (!scenario.recover || attempt == 1) {
						<-request.Context().Done()
						return nil, request.Context().Err()
					}
					_, count := mock.reply(prompt)
					payload := fmt.Sprintf(`{"usage":{"prompt_tokens":%d,"completion_tokens":1}}`, count)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
				})
				cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: "https://example.test", TimeoutSec: scenario.timeout}
				seen := make(map[string]bool)
				result := RunTokenizerFingerprintWithProgress(t.Context(), client, cfg, "test", func(done, total int, label string) {
					if done != len(seen)+1 || total != 7 || label == "" || seen[label] || (done == 1 && label != tokenLabels[0]) {
						t.Errorf("unexpected progress %d/%d %q after %v", done, total, label, seen)
					}
					seen[label] = true
				})
				if len(seen) != 7 || result.LatencyMs != scenario.elapsed.Milliseconds() || result.Status != scenario.status || result.ScorePct != scenario.score {
					t.Fatalf("progress %v, result %+v", seen, result)
				}
				for index := range calls {
					want := 1
					if index > 0 && index <= scenario.failed {
						want = 2
					}
					if got := calls[index].Load(); int(got) != want {
						t.Errorf("probe %d attempted %d times, want %d", index, got, want)
					}
				}
				if !scenario.recover && (!strings.Contains(result.Summary, fmt.Sprintf("已完成 %d/6 组特征核验", 6-scenario.failed)) || !strings.Contains(result.Raw, "deadline exceeded")) {
					t.Fatalf("missing coverage or error: %+v", result)
				}
			})
		})
	}
}

func TestTokenizerFingerprintScoresOnlyValidCounts(t *testing.T) {
	var calls atomic.Int32
	mock := &advancedMock{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		prompt := mock.prompt(body)
		_, count := mock.reply(prompt)
		switch prompt {
		case tokenTexts[1]:
			http.Error(writer, "rejected private-key", http.StatusTooManyRequests)
			return
		case tokenTexts[4]:
			count++
		case tokenTexts[6]:
			count = 0
		}
		fmt.Fprintf(writer, `{"usage":{"prompt_tokens":%d}}`, count)
	}))
	defer server.Close()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL, APIKey: "private-key"}
	result := RunTokenizerFingerprint(t.Context(), provider.NewClient(), cfg, "test")
	if calls.Load() != 7 || result.Status != "warn" || result.SecondaryMetric != "o200k_base" || result.ScorePct != 98.53 {
		t.Fatalf("expected one deviation of 1/17 across four features, got %d calls and %+v", calls.Load(), result)
	}
	if !strings.Contains(result.Raw, "HTTP 429") || strings.Contains(result.Raw, cfg.APIKey) || !strings.Contains(result.Summary, "4/6") {
		t.Fatalf("unexpected failure evidence: %+v", result)
	}
}

func TestTokenizerFingerprintStopsOnMissingBaselineUsage(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		fmt.Fprint(writer, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer server.Close()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}
	result := RunTokenizerFingerprint(t.Context(), provider.NewClient(), cfg, "test")
	if calls.Load() != 1 || result.Status != "skipped" {
		t.Fatalf("expected only the baseline, got %d calls and %+v", calls.Load(), result)
	}
}

func TestAdvancedProbesMismatchCases(t *testing.T) {
	for _, tc := range advancedCases {
		t.Run(tc.name, func(t *testing.T) {
			server, client, cfg, closeLog := newAdvancedMock(t, tc.proto, true)
			defer server.Close()
			defer closeLog()
			result := tc.run(t.Context(), client, cfg)
			if result.Status == "ok" || result.ScorePct < 0 || result.ScorePct >= 100 {
				t.Fatalf("mismatch unexpectedly passed: %+v", result)
			}
		})
	}
}

func TestAdvancedHTTPFailure(t *testing.T) {
	const message = "The chat messages is required"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, message, http.StatusBadRequest)
	}))
	defer server.Close()
	for _, tc := range advancedCases {
		t.Run(tc.name, func(t *testing.T) {
			result := tc.run(t.Context(), provider.NewClient(), provider.ChannelConfig{Proto: tc.proto, BaseURL: server.URL})
			if result.Status != "bad" || result.ScorePct != -1 || !strings.Contains(result.Summary, "请求失败") || strings.Contains(result.Summary, message) || !strings.Contains(result.Raw, "HTTP 400") || !strings.Contains(result.Raw, message) {
				t.Fatalf("unexpected HTTP failure: %+v", result)
			}
		})
	}
}

func TestAdvancedHTTPFailureRedactsCredentials(t *testing.T) {
	const apiKey = "opaque.channel+credential"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		key := strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
		http.Error(writer, "rejected "+key+" at /retry?token=retry-secret", http.StatusUnauthorized)
	}))
	defer server.Close()
	log, err := logger.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	client := provider.NewClient()
	client.Logger = log
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL, ChatPath: "/chat?key=query-secret&api_key=other-secret", APIKey: apiKey}
	result := RunTokenizerFingerprint(t.Context(), client, cfg, "test")
	if !strings.Contains(result.Raw, "HTTP 401") || !strings.Contains(result.Raw, "rejected ****") {
		t.Fatalf("unexpected error evidence: %s", result.Raw)
	}
	for _, secret := range []string{apiKey, "query-secret", "other-secret", "retry-secret"} {
		if strings.Contains(result.Raw, secret) || len(log.Query("", "http", secret, 1)) != 0 {
			t.Fatalf("credential leaked in evidence or HTTP logs: %s", result.Raw)
		}
	}
}

func TestAdvancedNetworkFailureTimeoutAndCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer server.Close()
	client := provider.NewClient()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}
	result := RunTokenizerFingerprint(t.Context(), client, cfg, "test")
	if result.Status != "bad" || result.ScorePct != -1 || !strings.Contains(result.Summary, "请求失败") || result.Raw == "" {
		t.Fatalf("unexpected connection failure: %+v", result)
	}
	expired, cancelTimeout := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancelTimeout()
	result = RunTokenizerFingerprint(expired, client, cfg, "test")
	if result.Status != "bad" || result.ScorePct != -1 || !strings.Contains(result.Summary, "超时") || !strings.Contains(result.Raw, "deadline exceeded") {
		t.Fatalf("unexpected timeout: %+v", result)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if result := RunTokenizerFingerprint(canceled, client, cfg, "test"); result.Status != "skipped" {
		t.Fatalf("unexpected cancellation: %+v", result)
	}
}

func TestCatalogVerifyRejectsExtraRows(t *testing.T) {
	task := catalogTask{items: []product{{id: "P1", category: "office", cents: 1250, stock: 2}}}
	test := &advancedProbe{}
	task.verify(test, 1, `[{"id":"P1","category":"office","price":12.50},{"id":"P2","category":"office","price":13.00}]`)

	if len(test.SubChecks) < 2 {
		t.Fatalf("expected catalog checks, got %+v", test.SubChecks)
	}
	if test.SubChecks[1].Passed {
		t.Fatalf("order check passed with extra row: %+v", test.SubChecks[1])
	}
}
