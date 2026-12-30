package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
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
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if len(request.Stop) > 0 {
			if request.MaxTokens != 512 {
				t.Errorf("stop max_tokens=%d", request.MaxTokens)
			}
			fmt.Fprint(w, `{"id":"stop","object":"chat.completion","model":"test","choices":[{"message":{"content":"ALPHA"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":129,"completion_tokens_details":{"reasoning_tokens":128},"total_tokens":131}}`)
			return
		}
		if request.MaxTokens != 12 {
			t.Errorf("max_tokens=%d", request.MaxTokens)
		}
		fmt.Fprint(w, `{"id":"limit","object":"chat.completion","model":"test","choices":[{"message":{"content":""},"finish_reason":"length"}],"usage":{"prompt_tokens":2,"completion_tokens":12,"completion_tokens_details":{"reasoning_tokens":12},"total_tokens":14}}`)
	}))
	defer server.Close()
	item, usage := RunParamsCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if measurement(t, item, "① 长度限制").Expected != "上限 12 Token" || measurement(t, item, "停止前回复").Value != "ALPHA" || item.Status != "ok" || usage.InputTokens != 4 || usage.OutputTokens != 141 || usage.ReasoningTokens != 140 {
		t.Fatalf("item=%+v usage=%+v", item, usage)
	}
}

func TestResponsesParamsCheckOnlyRequestsLimit(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var body struct {
			Limit int `json:"max_output_tokens"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil || body.Limit != 16 {
			t.Errorf("limit=%d err=%v", body.Limit, err)
		}
		fmt.Fprint(writer, `{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"},"usage":{"input_tokens":4,"output_tokens":16}}`)
	}))
	defer server.Close()
	item, usage := RunParamsCheck(t.Context(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoResponses, BaseURL: server.URL}, "test")
	if measurement(t, item, "② 停止词").Status != "skipped" || calls.Load() != 1 || item.Status != "ok" || usage.OutputTokens != 16 || strings.Contains(item.Raw, "stop=") {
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
	call := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		w.Header().Set("Content-Type", "application/json")
		cached := 0
		if call == 2 {
			cached = 100
		}
		fmt.Fprintf(w, `{"id":"cache-%d","object":"chat.completion","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":200,"completion_tokens":1,"total_tokens":201,"prompt_tokens_details":{"cached_tokens":%d}}}`, call, cached)
	}))
	defer server.Close()
	item, hit, _, usage := RunCacheCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if measurement(t, item, "第 2 次命中 / 输入").Value != "100 / 200 Token（50.0%）" || item.Status != "ok" || hit != 50 || usage.CachedTokens != 100 {
		t.Fatalf("item=%+v hit=%v usage=%+v", item, hit, usage)
	}
	if call != 2 {
		t.Fatalf("calls=%d", call)
	}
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":"cache","object":"chat.completion","choices":[{"message":{"content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":200,"completion_tokens":1,"total_tokens":201}}`)
	}))
	defer server.Close()
	item, hit, _, _ := RunCacheCheck(context.Background(), provider.NewClient(), provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}, "test")
	if item.Status != "warn" || item.Status == "bad" || hit != -1 {
		t.Fatalf("item=%+v hit=%v", item, hit)
	}
}

func TestCachePrefixIsFreshAndBounded(t *testing.T) {
	first, second := cachePrefix(), cachePrefix()
	estimatedTokens := len(strings.Fields(first)) + 3*strings.Count(first, "Note ")
	if estimatedTokens < 2200 || estimatedTokens > 2800 || first == second {
		t.Fatalf("estimated tokens=%d fresh=%t", estimatedTokens, first != second)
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
	if strings.Count(item.Raw, "err=HTTP 401") != 2 || strings.Contains(item.Raw, apiKey) || strings.Contains(item.Raw, "query-secret") {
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
		{true, 800 * time.Millisecond, 0, 20, "缓存未命中，但二次响应明显变快"},
		{false, 800 * time.Millisecond, -1, 20, "未返回缓存计数，但二次响应明显变快"},
		{true, time.Second, 0, 0, "连续发送相同长背景时缓存未命中，响应速度无变化"},
		{false, time.Second, -1, 0, "未返回缓存计数，响应速度无变化"},
	} {
		second := provider.CallResult{StartedAt: start, FirstTextAt: start.Add(tc.wait), CacheReported: tc.reported}
		item, hit, speedup, _ := evaluateCacheCheck(2*time.Second, first, second, nil, nil)
		if !strings.Contains(measurement(t, item, "首字延迟 (TTFT)").Value, tc.wait.String()) {
			t.Errorf("wait=%v details=%+v", tc.wait, item.Details)
		}
		if item.Status != "warn" || hit != tc.hit || speedup != tc.speedup || item.Summary != tc.summary {
			t.Errorf("reported=%t wait=%v: item=%+v hit=%v speedup=%v", tc.reported, tc.wait, item, hit, speedup)
		}
	}
}
