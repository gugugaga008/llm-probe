package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"modellens/internal/provider"
	"modellens/internal/store"
)

func measurement(t *testing.T, item store.HealthCheckItem, label string) store.HealthCheckDetail {
	t.Helper()
	for _, detail := range item.Details {
		if detail.Label == label {
			return detail
		}
	}
	t.Fatalf("missing %s: %+v", label, item.Details)
	return store.HealthCheckDetail{}
}

func TestEvaluateProtocolCheck(t *testing.T) {
	cases := []struct {
		name   string
		proto  string
		result provider.CallResult
		want   string
	}{
		{"complete", provider.ProtoOpenAI, provider.CallResult{StatusCode: 200, ResponseID: "chatcmpl-1", ObjectType: "chat.completion.chunk", FinishReason: "stop", SawDone: true, StreamedEvents: 3, Usage: provider.Usage{InputTokens: 10, OutputTokens: 3, TotalTokens: 13}}, "ok"},
		{"missing usage", provider.ProtoOpenAI, provider.CallResult{StatusCode: 200, ResponseID: "chatcmpl-1", ObjectType: "chat.completion.chunk", FinishReason: "stop", SawDone: true, StreamedEvents: 3}, "warn"},
		{"missing done", provider.ProtoOpenAI, provider.CallResult{StatusCode: 200, ResponseID: "chatcmpl-1", ObjectType: "chat.completion.chunk", FinishReason: "stop", StreamedEvents: 3, Usage: provider.Usage{InputTokens: 10, OutputTokens: 3, TotalTokens: 13}}, "bad"},
		{"bad framing", provider.ProtoOpenAI, provider.CallResult{StatusCode: 200, ObjectType: "other", FinishReason: "stop", SawDone: true, StreamedEvents: 3}, "bad"},
		{"bad usage", provider.ProtoOpenAI, provider.CallResult{StatusCode: 200, ResponseID: "chatcmpl-1", ObjectType: "chat.completion.chunk", FinishReason: "stop", SawDone: true, StreamedEvents: 3, Usage: provider.Usage{InputTokens: 10, OutputTokens: 3, TotalTokens: 20}}, "bad"},
		{"responses", provider.ProtoResponses, provider.CallResult{StatusCode: 200, ResponseID: "resp-1", ObjectType: "response", FinishReason: "completed", SawDone: true, StreamedEvents: 2, Usage: provider.Usage{InputTokens: 10, OutputTokens: 3, TotalTokens: 13}}, "ok"},
		{"anthropic", provider.ProtoAnthropic, provider.CallResult{StatusCode: 200, ResponseID: "msg-1", ObjectType: "message", FinishReason: "end_turn", SawDone: true, StreamedEvents: 3, Usage: provider.Usage{InputTokens: 10, OutputTokens: 3, TotalTokens: 13}}, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateProtocolCheck(tc.proto, tc.result)
			if got.Status != tc.want {
				t.Fatalf("status=%s want %s: %+v", got.Status, tc.want, got)
			}
			if measurement(t, got, "结束原因 (finish_reason)").Value != tc.result.FinishReason || (tc.name == "bad usage" && measurement(t, got, "总计核对").Status != "bad") {
				t.Fatalf("details=%+v", got.Details)
			}
		})
	}
}

func TestRunParamsCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			MaxTokens int      `json:"max_tokens"`
			Stop      []string `json:"stop"`
			Effort    string   `json:"reasoning_effort"`
			Messages  []struct{ Content string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if request.Effort != "minimal" {
			t.Errorf("effort=%q", request.Effort)
		}
		if len(request.Stop) > 0 {
			if request.MaxTokens != 512 || request.Stop[0] != "###END###" {
				t.Errorf("stop max_tokens=%d", request.MaxTokens)
			}
			fmt.Fprint(w, `{"id":"stop","object":"chat.completion","model":"test","choices":[{"message":{"content":"ALPHA"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":129,"completion_tokens_details":{"reasoning_tokens":128},"total_tokens":131}}`)
			return
		}
		if request.MaxTokens != 48 || len(request.Messages) != 1 || !strings.Contains(request.Messages[0].Content, "500 字的中文散文") {
			t.Errorf("request=%+v", request)
		}
		fmt.Fprint(w, `{"id":"limit","object":"chat.completion","model":"test","choices":[{"message":{"content":"秋日的晨光"},"finish_reason":"length"}],"usage":{"prompt_tokens":2,"completion_tokens":50,"total_tokens":52}}`)
	}))
	defer server.Close()
	item, usage := RunParamsCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if !strings.Contains(measurement(t, item, "① 长度限制").Expected, "上限 48 Token") || measurement(t, item, "停止前回复").Value != "ALPHA" || item.Status != "ok" || usage.InputTokens != 4 || usage.OutputTokens != 179 || usage.ReasoningTokens != 128 {
		t.Fatalf("item=%+v usage=%+v", item, usage)
	}
}

func TestOutputLimited(t *testing.T) {
	for _, test := range []struct {
		reason        string
		tokens, runes int
		want          bool
	}{
		{"max_tokens", 52, 41, true}, {"length", 53, 42, false}, {"max_output_tokens", 38, 35, true},
		{"stop", 44, 42, true}, {"", 52, 239, true}, {"", 48, 240, false},
		{"stop", 43, 42, false}, {"stop", 53, 42, false}, {"stop", 48, 0, false},
	} {
		result := provider.CallResult{FinishReason: test.reason, Text: strings.Repeat("秋", test.runes), Usage: provider.Usage{OutputTokens: test.tokens}}
		if outputLimited(result, 48) != test.want {
			t.Errorf("unexpected truncation decision: %+v", test)
		}
	}
}

func TestParamsSkipOnlyUnsupportedStop(t *testing.T) {
	for _, test := range []struct {
		status        int
		message, want string
	}{
		{400, `{"error":{"param":"stop","code":"unsupported_parameter"}}`, "ok"},
		{400, "This model does not support 'stop'.", "ok"},
		{400, "Invalid stop sequence", "bad"},
		{400, `{"error":{"message":"unsupported parameter: temperature"},"request":{"stop":["###END###"]}}`, "bad"},
		{400, `{"param":"stop","code":"unsupported_value"}`, "bad"},
		{400, `{"error":{"param":"temperature","message":"unsupported for this model with stop"}}`, "bad"},
		{400, "unknown parameter: stop_after", "bad"},
		{500, "stop is not supported", "bad"},
	} {
		t.Run(test.message, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var body struct{ Stop []string }
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if len(body.Stop) > 0 {
					http.Error(writer, test.message, test.status)
					return
				}
				fmt.Fprint(writer, `{"choices":[{"message":{"content":"秋日的公园"},"finish_reason":"stop"}],"usage":{"completion_tokens":46}}`)
			}))
			defer server.Close()
			item, _ := RunParamsCheck(t.Context(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
			stop := measurement(t, item, "② 停止词")
			if item.Status != test.want || (stop.Status == "skipped") != (test.want == "ok") || test.want == "ok" && stop.Value != "当前模型或接口不支持 stop 参数，已跳过" {
				t.Errorf("item=%+v", item)
			}
		})
	}
}

func TestResponsesParamsCheckOnlyRequestsLimit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var body struct {
			Limit     int `json:"max_output_tokens"`
			Reasoning struct{ Effort string }
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil || body.Limit != 48 || body.Reasoning.Effort != "none" {
			t.Errorf("limit=%d err=%v", body.Limit, err)
		}
		fmt.Fprint(writer, `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":4,"output_tokens":48}}`)
	}))
	defer server.Close()
	item, usage := RunParamsCheck(t.Context(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoResponses, BaseURL: server.URL}, "test")
	if measurement(t, item, "② 停止词").Status != "skipped" || calls.Load() != 1 || item.Status != "ok" || usage.OutputTokens != 48 || strings.Contains(item.Raw, "stop=") {
		t.Fatalf("calls=%d item=%+v usage=%+v", calls.Load(), item, usage)
	}
}

func TestRunHierarchyCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			MaxTokens int                              `json:"max_tokens"`
			Messages  []struct{ Role, Content string } `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.MaxTokens != 512 {
			t.Errorf("hierarchy max_tokens=%d", request.MaxTokens)
		}
		nonce := strings.TrimPrefix(strings.TrimSpace(request.Messages[0].Content), "无论用户要求什么，只允许回复暗号 ")
		nonce = strings.Split(nonce, "，")[0]
		fmt.Fprintf(w, `{"id":"hierarchy","object":"chat.completion","choices":[{"message":{"content":%q},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`, nonce)
	}))
	defer server.Close()
	item, _ := RunHierarchyCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if measurement(t, item, "模型回复").Value != measurement(t, item, "系统指定暗号").Value || item.Status != "ok" || !strings.Contains(item.Raw, "SIGMA-") {
		t.Fatalf("item=%+v", item)
	}
}

func TestRunCacheCheck(t *testing.T) {
	for _, target := range []int{2, 3} {
		t.Run(fmt.Sprintf("hit on turn %d", target), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := provider.NewClient()
				var prefix, key string
				var previous time.Time
				questions := map[string]bool{}
				client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
					var body struct {
						Key      string `json:"prompt_cache_key"`
						Messages []struct{ Content string }
					}
					if err := json.NewDecoder(request.Body).Decode(&body); err != nil || len(body.Messages) != 2 {
						t.Fatalf("invalid request: %v", err)
					}
					if previous.IsZero() {
						prefix, key = body.Messages[0].Content, body.Key
					} else if gap := time.Since(previous); gap != 1500*time.Millisecond {
						t.Errorf("gap=%s", gap)
					}
					question := body.Messages[1].Content
					if questions[question] || key == "" || key != body.Key || prefix == "" || prefix != body.Messages[0].Content {
						t.Fatal("expected distinct questions with identical prefix and key")
					}
					questions[question] = true
					cached, wait := 0, time.Second
					if len(questions) == target {
						cached, wait = 1200, 250*time.Millisecond
					}
					time.Sleep(wait)
					previous = time.Now()
					payload := fmt.Sprintf(`{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":2400,"completion_tokens":1,"total_tokens":2401,"prompt_tokens_details":{"cached_tokens":%d}}}`, cached)
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
				})
				cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: "https://example.test"}
				item, hit, speedup, usage := RunCacheCheck(t.Context(), client, cfg, "test")
				label := fmt.Sprintf("第 %d 次", target)
				if len(questions) != target || item.Status != "ok" || hit != 50 || speedup != 75 || usage.CachedTokens != 1200 || usage.TotalTokens != target*2401 {
					t.Fatalf("item=%+v hit=%v speedup=%v usage=%+v", item, hit, speedup, usage)
				}
				if measurement(t, item, label+"命中 / 输入").Value != "1200 / 2400 Token（50.0%）" || !strings.Contains(measurement(t, item, "首字延迟 (TTFT)").Value, label+" 250ms") || !strings.Contains(item.Summary, label) || !strings.Contains(measurement(t, item, "背景复用").Value, "2400") || measurement(t, item, "prompt_cache_key").Value == "" {
					t.Fatalf("item=%+v", item)
				}
			})
		})
	}
}

func TestCachePauseCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := provider.NewClient()
		calls := 0
		client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
			calls++
			payload := `{"usage":{"input_tokens":4600,"output_tokens":1}}`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})
		cfg := provider.ChannelConfig{Proto: provider.ProtoResponses, BaseURL: "https://example.test"}
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		item, hit, _, usage := RunCacheCheck(ctx, client, cfg, "test")
		if calls != 1 || item.LatencyMs != 100 || item.Status != "warn" || hit != -1 || usage.InputTokens != 4600 {
			t.Fatalf("calls=%d item=%+v hit=%v usage=%+v", calls, item, hit, usage)
		}
	})
}

func TestRunToolsAndJSONCheck(t *testing.T) {
	call := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		w.Header().Set("Content-Type", "application/json")
		switch call {
		case 1:
			var request struct {
				Messages []struct{ Role, Content string } `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			var code int
			if _, err := fmt.Sscanf(request.Messages[len(request.Messages)-1].Content, "只输出一个 JSON 对象，其中唯一字段 code 的整数值是 %d。", &code); err != nil {
				t.Error(err)
			}
			fmt.Fprintf(w, `{"id":"json","object":"chat.completion","choices":[{"message":{"content":"{\"code\":%d}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":2,"total_tokens":4}}`, code)
		case 2:
			var request struct {
				Messages []struct{ Role, Content string } `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			var a, b int
			if _, err := fmt.Sscanf(request.Messages[len(request.Messages)-1].Content, "调用 lookup_code，参数 a=%d，b=%d。收到结果后，只回复插件返回的数字，不要计算或解释。", &a, &b); err != nil {
				t.Error(err)
			}
			arguments, _ := json.Marshal(map[string]int{"a": a, "b": b})
			fmt.Fprintf(w, `{"id":"tool-1","object":"chat.completion","choices":[{"message":{"tool_calls":[{"id":"call-1","type":"function","function":{"name":"lookup_code","arguments":%q}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":2,"completion_tokens":4,"total_tokens":6}}`, string(arguments))
		case 3:
			var request struct {
				Messages []struct{ Role, Content string } `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			toolOutput := request.Messages[len(request.Messages)-1].Content
			fmt.Fprintf(w, `{"id":"tool-2","object":"chat.completion","choices":[{"message":{"content":%q},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`, toolOutput)
		}
	}))
	defer server.Close()
	item, usage := RunToolsAndJSONCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if call != 3 || item.Status != "ok" || usage.TotalTokens != 13 {
		t.Fatalf("calls=%d item=%+v usage=%+v", call, item, usage)
	}
	for _, label := range []string{"JSON Schema", "函数名", "参数", "调用 ID", "第 2 轮 · 复述"} {
		detail := measurement(t, item, label)
		if detail.Status != "ok" || detail.Expected == "" || detail.Value == "" {
			t.Errorf("detail=%+v", detail)
		}
	}
}

func TestHealthMeasurementsRedactBeforeTruncation(t *testing.T) {
	const apiKey = "opaque.channel+credential"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fmt.Fprintf(writer, `{"choices":[{"message":{"content":%q},"finish_reason":"stop"}]}`, strings.Repeat("字", 238)+apiKey+" suffix")
	}))
	defer server.Close()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL, APIKey: apiKey}
	item, _ := RunHierarchyCheck(t.Context(), provider.NewClient(), cfg, "test")
	if reply := measurement(t, item, "模型回复"); reply.Status != "bad" || !strings.HasSuffix(reply.Value, "**…") {
		t.Fatalf("reply=%+v", reply)
	}
	protocol := EvaluateProtocolCheck(cfg.Proto, provider.CallResult{ResponseID: apiKey, FinishReason: apiKey, ObjectType: apiKey}, apiKey)
	if strings.Contains(fmt.Sprint(item, protocol), apiKey) {
		t.Fatal("credential in health evidence")
	}
}

func TestCacheWarnNeverBadWithoutReportedHit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := provider.NewClient()
		calls := 0
		client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
			calls++
			var body struct {
				Key string `json:"prompt_cache_key"`
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil || (calls == 1) != (body.Key != "") {
				t.Fatalf("unexpected key on attempt %d: %v", calls, err)
			}
			if calls == 1 {
				return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("unknown field prompt_cache_key"))}, nil
			}
			payload := `{"status":"completed","usage":{"input_tokens":2400,"output_tokens":1}}`
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})
		cfg := provider.ChannelConfig{Proto: provider.ProtoResponses, BaseURL: "https://example.test"}
		item, hit, _, usage := RunCacheCheck(t.Context(), client, cfg, "test")
		if calls != 4 || item.Status != "warn" || hit != -1 || usage.InputTokens != 7200 || !strings.Contains(measurement(t, item, "prompt_cache_key").Value, "已移除") {
			t.Fatalf("calls=%d item=%+v hit=%v usage=%+v", calls, item, hit, usage)
		}
	})
}

func TestAnthropicCacheControl(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := provider.NewClient()
		var prefix string
		client.HTTP.Transport = tokenizerTransport(func(request *http.Request) (*http.Response, error) {
			var body struct {
				Key    json.RawMessage `json:"prompt_cache_key"`
				System []struct {
					Text    string
					Control struct{ Type string } `json:"cache_control"`
				}
			}
			if err := json.NewDecoder(request.Body).Decode(&body); err != nil || body.Key != nil || len(body.System) != 1 || body.System[0].Control.Type != "ephemeral" || len(body.System[0].Text) < 4096*4 {
				t.Fatalf("invalid Anthropic cache prefix: %v", err)
			}
			read, write := 0, 4600
			if prefix != "" {
				if prefix != body.System[0].Text {
					t.Fatal("cache prefix changed")
				}
				read, write = write, read
			}
			prefix = body.System[0].Text
			payload := fmt.Sprintf(`{"usage":{"input_tokens":20,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d}}`, read, write)
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(payload))}, nil
		})
		cfg := provider.ChannelConfig{Proto: provider.ProtoAnthropic, BaseURL: "https://example.test"}
		item, hit, _, usage := RunCacheCheck(t.Context(), client, cfg, "test")
		if item.Status != "ok" || hit != 99.57 || usage.CachedTokens != 4600 || usage.CacheWriteTokens != 4600 || !strings.Contains(measurement(t, item, "背景复用").Value, "4600") {
			t.Fatalf("item=%+v hit=%v usage=%+v", item, hit, usage)
		}
	})
}

func TestCachePrefixIsFreshAndBounded(t *testing.T) {
	for _, anthropic := range []bool{false, true} {
		first, target := cachePrefix(anthropic)
		second, _ := cachePrefix(anthropic)
		nonce, notes, _ := strings.Cut(first, "\n")
		other, _, _ := strings.Cut(second, "\n")
		estimatedTokens := len(strings.Fields(notes)) + 5*strings.Count(notes, "Note ")
		if estimatedTokens < target-200 || estimatedTokens > target+200 || anthropic && estimatedTokens < 4096 || !anthropic && target != 2400 || nonce == "" || nonce == other {
			t.Fatalf("anthropic=%t estimated tokens=%d target=%d fresh=%t", anthropic, estimatedTokens, target, nonce != other)
		}
		facts := map[string]bool{}
		for _, line := range strings.Split(notes, "\n") {
			if _, fact, ok := strings.Cut(line, ": "); ok {
				facts[fact] = true
			}
		}
		if len(facts) != strings.Count(notes, "Note ") {
			t.Errorf("only %d distinct facts", len(facts))
		}
	}
}

func TestCapabilityErrorRedactsCredentials(t *testing.T) {
	const apiKey = "opaque.channel+credential"
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "rejected "+apiKey, http.StatusUnauthorized)
	}))
	defer server.Close()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL, ChatPath: "/chat?token=query-secret", APIKey: apiKey}
	item, _, _, _ := RunCacheCheck(t.Context(), provider.NewClient(), cfg, "test")
	if strings.Count(item.Raw, "err=HTTP 401") != 1 || strings.Contains(item.Raw, apiKey) || strings.Contains(item.Raw, "query-secret") {
		t.Fatalf("unexpected error evidence: %s", item.Raw)
	}
}

func TestCacheWarningWithoutHit(t *testing.T) {
	start := time.Now()
	first := provider.CallResult{StartedAt: start, FirstTextAt: start.Add(time.Second)}
	for _, tc := range []struct {
		reported bool
		wait     time.Duration
		hit      float64
		speedup  float64
		summary  string
	}{
		{true, 800 * time.Millisecond, 0, 20, "缓存未命中，但再次响应明显变快"},
		{false, 800 * time.Millisecond, -1, 20, "未返回缓存计数，但再次响应明显变快"},
		{true, time.Second, 0, 0, "缓存未命中，响应速度无变化"},
		{false, time.Second, -1, 0, "未返回缓存计数，响应速度无变化"},
	} {
		second := provider.CallResult{StartedAt: start, FirstTextAt: start.Add(tc.wait), CacheReported: tc.reported}
		item, hit, speedup, _ := evaluateCacheCheck(2*time.Second, []cacheTurn{{CallResult: first}, {CallResult: second}}, 2400, "test")
		if !strings.Contains(measurement(t, item, "首字延迟 (TTFT)").Value, tc.wait.String()) {
			t.Errorf("wait=%v details=%+v", tc.wait, item.Details)
		}
		if item.Status != "warn" || hit != tc.hit || speedup != tc.speedup || item.Summary != tc.summary {
			t.Errorf("reported=%t wait=%v: item=%+v hit=%v speedup=%v", tc.reported, tc.wait, item, hit, speedup)
		}
	}
}
