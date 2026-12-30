package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOpenAIParameterFallbacks(t *testing.T) {
	for _, protocol := range []string{ProtoOpenAI, ProtoResponses} {
		t.Run(protocol, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				var payload map[string]json.RawMessage
				if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
					t.Error(err)
					return
				}
				attempt := calls.Add(1)
				if protocol == ProtoOpenAI && attempt == 1 {
					if string(payload["max_tokens"]) != "48" || payload["max_completion_tokens"] != nil || string(payload["prompt_cache_key"]) != `"journal"` {
						t.Errorf("incorrect initial payload: %s", payload)
					}
					http.Error(writer, `{"error":{"message":"Unsupported parameter: 'max_tokens'. Use 'max_completion_tokens' instead."}}`, http.StatusBadRequest)
					return
				}
				limit, keyAttempt := "max_output_tokens", int32(1)
				if protocol == ProtoOpenAI {
					limit, keyAttempt = "max_completion_tokens", 2
				}
				if string(payload[limit]) != "48" || payload["max_tokens"] != nil || string(payload["model"]) != `"test"` {
					t.Errorf("incorrect limit: %s", payload)
				}
				if attempt == keyAttempt {
					if string(payload["prompt_cache_key"]) != `"journal"` {
						t.Error("missing cache key")
					}
					http.Error(writer, `unknown field "prompt_cache_key"`, http.StatusBadRequest)
					return
				}
				if payload["prompt_cache_key"] != nil || attempt != keyAttempt+1 {
					t.Errorf("unexpected retry: attempt %d, %s", attempt, payload)
				}
				fmt.Fprint(writer, `{"choices":[{"message":{"content":"ok"}}],"output":[{"content":[{"text":"ok"}]}]}`)
			}))
			defer server.Close()
			req := ChatRequest{Model: "test", Prompt: "question", PromptCacheKey: "journal", MaxTokens: 48}
			result, err := NewClient().StreamChat(t.Context(), ChannelConfig{Proto: protocol, BaseURL: server.URL}, req, func(event StreamEvent) {
				if event.StatusCode != http.StatusOK {
					t.Errorf("intermediate status %d", event.StatusCode)
				}
			})
			if err != nil || !result.CacheKeyRejected || result.Text != "ok" {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
}

func TestOpenAIParameterFallbackBoundaries(t *testing.T) {
	for _, test := range []struct {
		status   int
		message  string
		attempts int32
	}{
		{400, "unknown parameter: prompt_cache_key", 2},
		{400, "use max_completion_tokens instead", 2},
		{400, "prompt_cache_key must be a string", 1},
		{400, "unsupported parameter: temperature", 1},
		{429, "unknown field prompt_cache_key", 1},
		{500, "max_completion_tokens unavailable", 1},
	} {
		t.Run(test.message, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				http.Error(writer, test.message, test.status)
			}))
			defer server.Close()
			cfg := ChannelConfig{Proto: ProtoOpenAI, BaseURL: server.URL}
			_, err := NewClient().StreamChat(t.Context(), cfg, ChatRequest{PromptCacheKey: "journal", MaxTokens: 48}, nil)
			if err == nil || calls.Load() != test.attempts {
				t.Fatalf("attempts=%d error=%v", calls.Load(), err)
			}
		})
	}
}

func TestAudioPayloads(t *testing.T) {
	for _, protocol := range []string{ProtoOpenAI, ProtoResponses, ProtoAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if protocol == ProtoAnthropic {
					t.Error("Anthropic must not send a text-only fallback")
					return
				}
				var body map[string]json.RawMessage
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				key, textType := "messages", "text"
				if protocol == ProtoResponses {
					key, textType = "input", "input_text"
				}
				var messages []struct {
					Role    string
					Content json.RawMessage
				}
				if err := json.Unmarshal(body[key], &messages); err != nil || len(messages) == 0 {
					t.Error(string(body[key]))
					return
				}
				if len(messages) == 3 && (string(messages[0].Content) != `"old"` || string(messages[1].Content) != `"reply"`) {
					t.Error("history modified")
				}
				last := messages[len(messages)-1]
				var content []struct {
					Type, Text string
					Audio      struct{ Data, Format string } `json:"input_audio"`
				}
				if last.Role != "user" || json.Unmarshal(last.Content, &content) != nil || len(content) != 2 || content[0].Type != textType || content[0].Text != "listen" || content[1].Type != "input_audio" || content[1].Audio.Format != "wav" || content[1].Audio.Data != "UklGRg==" {
					t.Error(string(last.Content))
				}
				fmt.Fprint(writer, `{}`)
			}))
			defer server.Close()
			client := NewClient()
			cfg := ChannelConfig{Proto: protocol, BaseURL: server.URL}
			req := ChatRequest{Model: "alias", Prompt: "listen"}
			_, err := client.ChatTurn(t.Context(), cfg, req, TurnOptions{AudioWAV: []byte("RIFF"), History: []Exchange{{"old", "reply"}}})
			if (protocol == ProtoAnthropic) != (err != nil) {
				t.Fatalf("ChatTurn error: %v", err)
			}
			req.AudioWAV = []byte("RIFF")
			_, err = client.StreamChat(t.Context(), cfg, req, nil)
			if (protocol == ProtoAnthropic) != (err != nil) {
				t.Fatalf("direct error: %v", err)
			}
		})
	}
}

func TestResolveEndpoints(t *testing.T) {
	cases := []struct {
		base, proto, custom, want string
	}{
		{"https://api.openai.com", ProtoOpenAI, "", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1/", ProtoOpenAI, "", "https://api.openai.com/v1/chat/completions"},
		{"https://api.openai.com/v1", ProtoResponses, "", "https://api.openai.com/v1/responses"},
		{"https://api.anthropic.com", ProtoAnthropic, "", "https://api.anthropic.com/v1/messages"},
		{"api.relay.dev/v1", ProtoAnthropic, "", "https://api.relay.dev/v1/messages"},
		{"https://api.relay.dev/v1/chat/completions", ProtoOpenAI, "", "https://api.relay.dev/v1/chat/completions"},
	}
	for _, tc := range cases {
		got := ResolveChatEndpoint(tc.base, tc.proto, tc.custom)
		if got != tc.want {
			t.Errorf("ResolveChatEndpoint(%q,%q) = %q, want %q", tc.base, tc.proto, got, tc.want)
		}
	}
}

func TestResponsesTerminalOutputFallback(t *testing.T) {
	for _, test := range []struct{ name, deltas, text, thinking string }{
		{"both", `data: {"type":"response.reasoning_text.delta","delta":"plan"}

data: {"type":"response.output_text.delta","delta":"hello"}

`, "hello", "plan"},
		{"reasoning only", "data: {\"type\":\"response.reasoning_text.delta\",\"delta\":\"plan\"}\n\n", "", "plan"},
		{"fallback", "", "hello", "plan"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writer.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(writer, test.deltas, `data: {"type":"response.completed","response":{"id":"resp","status":"completed","output":[{"type":"reasoning","summary":[{"text":"plan"}]},{"type":"message","content":[{"text":"hello"}]}],"usage":{"input_tokens":2,"output_tokens":3}}}`, "\n\n")
			}))
			defer server.Close()
			var text, thinking string
			result, err := NewClient().StreamChat(t.Context(), ChannelConfig{Proto: ProtoResponses, BaseURL: server.URL}, ChatRequest{Stream: true}, func(event StreamEvent) {
				text += event.TextDelta
				thinking += event.ThinkingDelta
			})
			if err != nil || text != test.text || thinking != test.thinking || result.Text != text || result.ThinkingText != thinking || result.Usage.OutputTokens != 3 || !result.SawDone || result.ResponseID != "resp" {
				t.Fatalf("result=%+v callback=%q/%q err=%v", result, text, thinking, err)
			}
		})
	}
}

func TestStreamErrors(t *testing.T) {
	for _, test := range []struct{ proto, event, data, want string }{
		{ProtoResponses, "response.failed", `{"response":{"status":"failed","error":{"message":"quota"},"usage":{"input_tokens":5}}}`, "quota"},
		{ProtoResponses, "", `{"type":"error","message":"quota"}`, "quota"},
		{ProtoAnthropic, "error", `{"type":"error","error":{"message":"overloaded"}}`, "overloaded"},
		{ProtoOpenAI, "", `{"error":{"message":"invalid model"}}`, "invalid model"},
		{ProtoOpenAI, "error", `{"message":"quota"}`, "quota"},
		{ProtoOpenAI, "", `[DONE]`, "empty"},
	} {
		t.Run(test.proto+test.event, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				writer.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(writer, "event: %s\ndata: %s\n\ndata: [DONE]\n\n", test.event, test.data)
			}))
			defer server.Close()
			result, err := NewClient().StreamChat(t.Context(), ChannelConfig{Proto: test.proto, BaseURL: server.URL}, ChatRequest{Stream: true}, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) || !result.InvalidFrame || (test.event == "response.failed" && result.Usage.InputTokens != 5) {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
}

func TestStreamThreeProtocols(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"reasoning_content\":\"think \"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"content\":\"world\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"total_tokens\":15,\"prompt_tokens_details\":{\"cached_tokens\":3}}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	mux.HandleFunc("/v1/responses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.reasoning_summary_text.delta\ndata: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"plan\"}\n\n")
		fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"RespOK\"}\n\n")
		fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp-1\",\"object\":\"response\",\"model\":\"gpt-5.4-resp\",\"usage\":{\"input_tokens\":12,\"output_tokens\":6,\"total_tokens\":18,\"input_tokens_details\":{\"cached_tokens\":4}}}}\n\n")
	})
	mux.HandleFunc("/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "sk-ant-test" {
			http.Error(w, "missing key", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg-1\",\"type\":\"message\",\"model\":\"claude-opus-4-6\",\"usage\":{\"input_tokens\":11,\"output_tokens\":1}}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hmm\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"AntOK\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":7,\"cache_read_input_tokens\":2,\"cache_creation_input_tokens\":4}}\n\n")
		fmt.Fprint(w, "event: message_stop\ndata: {}\n\n")
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient()
	ctx := context.Background()

	// OpenAI Chat
	r1, err := c.StreamChat(ctx, ChannelConfig{Proto: ProtoOpenAI, BaseURL: srv.URL, APIKey: "sk-oai"}, ChatRequest{Model: "gpt-5.4", Prompt: "hi", Effort: "high", Stream: true}, nil)
	if err != nil || r1.Text != "Hello world" || r1.ThinkingText != "think " || r1.ReturnedModel != "gpt-5.4-2026" {
		t.Fatalf("openai failed: %+v err=%v", r1, err)
	}
	if r1.ResponseID != "chat-1" || r1.ObjectType != "chat.completion.chunk" || r1.FinishReason != "stop" || !r1.SawDone || r1.StreamedEvents != 4 || r1.Usage.CachedTokens != 3 {
		t.Fatalf("openai telemetry/usage: %+v", r1)
	}

	// OpenAI Responses
	r2, err := c.StreamChat(ctx, ChannelConfig{Proto: ProtoResponses, BaseURL: srv.URL, APIKey: "sk-oai"}, ChatRequest{Model: "gpt-5.4", Prompt: "hi", Effort: "high", Stream: true}, nil)
	if err != nil || r2.Text != "RespOK" || r2.ThinkingText != "plan" || r2.ReturnedModel != "gpt-5.4-resp" {
		t.Fatalf("responses failed: %+v err=%v", r2, err)
	}
	if r2.ResponseID != "resp-1" || r2.ObjectType != "response" || r2.FinishReason != "completed" || !r2.SawDone || r2.Usage.CachedTokens != 4 {
		t.Fatalf("responses telemetry/usage: %+v", r2)
	}

	// Anthropic Messages
	r3, err := c.StreamChat(ctx, ChannelConfig{Proto: ProtoAnthropic, BaseURL: srv.URL, APIKey: "sk-ant-test", AuthMode: "x-api-key"}, ChatRequest{Model: "claude-opus-4-6", Prompt: "hi", Effort: "low", Stream: true}, nil)
	if err != nil || r3.Text != "AntOK" || r3.ThinkingText != "hmm" || r3.ReturnedModel != "claude-opus-4-6" {
		t.Fatalf("anthropic failed: %+v err=%v", r3, err)
	}
	if r3.ResponseID != "msg-1" || r3.ObjectType != "message" || r3.FinishReason != "end_turn" || !r3.SawDone || r3.Usage.InputTokens != 17 || r3.Usage.CachedTokens != 2 || r3.Usage.CacheWriteTokens != 4 {
		t.Fatalf("anthropic telemetry/usage: %+v", r3)
	}
}
