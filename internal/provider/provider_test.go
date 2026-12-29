package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

func TestStreamThreeProtocols(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"reasoning_content\":\"think \"}}]}\n\n")
		fmt.Fprint(w, "data: {\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		fmt.Fprint(w, "data: {\"model\":\"gpt-5.4-2026\",\"choices\":[{\"delta\":{\"content\":\"world\"}}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5,\"total_tokens\":15}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	mux.HandleFunc("/v1/responses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: response.reasoning_summary_text.delta\ndata: {\"type\":\"response.reasoning_summary_text.delta\",\"delta\":\"plan\"}\n\n")
		fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"RespOK\"}\n\n")
		fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"model\":\"gpt-5.4-resp\",\"usage\":{\"input_tokens\":12,\"output_tokens\":6,\"total_tokens\":18}}}\n\n")
	})
	mux.HandleFunc("/v1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "sk-ant-test" {
			http.Error(w, "missing key", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"claude-opus-4-6\",\"usage\":{\"input_tokens\":11,\"output_tokens\":1}}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hmm\"}}\n\n")
		fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"AntOK\"}}\n\n")
		fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":7}}\n\n")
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

	// OpenAI Responses
	r2, err := c.StreamChat(ctx, ChannelConfig{Proto: ProtoResponses, BaseURL: srv.URL, APIKey: "sk-oai"}, ChatRequest{Model: "gpt-5.4", Prompt: "hi", Effort: "high", Stream: true}, nil)
	if err != nil || r2.Text != "RespOK" || r2.ThinkingText != "plan" || r2.ReturnedModel != "gpt-5.4-resp" {
		t.Fatalf("responses failed: %+v err=%v", r2, err)
	}

	// Anthropic Messages
	r3, err := c.StreamChat(ctx, ChannelConfig{Proto: ProtoAnthropic, BaseURL: srv.URL, APIKey: "sk-ant-test", AuthMode: "x-api-key"}, ChatRequest{Model: "claude-opus-4-6", Prompt: "hi", Effort: "low", Stream: true}, nil)
	if err != nil || r3.Text != "AntOK" || r3.ThinkingText != "hmm" || r3.ReturnedModel != "claude-opus-4-6" {
		t.Fatalf("anthropic failed: %+v err=%v", r3, err)
	}
}
