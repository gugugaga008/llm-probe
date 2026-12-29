package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

func (c *Client) callOpenAI(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	endpoint := ResolveChatEndpoint(cfg.BaseURL, ProtoOpenAI, cfg.ChatPath)
	messages := make([]map[string]any, 0, 2)
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.System})
	}
	messages = append(messages, map[string]any{"role": "user", "content": req.Prompt})

	payload := map[string]any{
		"model":    req.Model,
		"messages": messages,
		"stream":   req.Stream,
	}
	if req.Stream {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}

	switch req.Effort {
	case "low", "medium", "high":
		payload["reasoning_effort"] = req.Effort
	case "xhigh":
		payload["reasoning_effort"] = "high"
	case "off":
		payload["reasoning_effort"] = "minimal"
	}

	httpReq, err := c.newRequest(ctx, "POST", endpoint, payload, cfg)
	if err != nil {
		return CallResult{}, err
	}

	started := time.Now()
	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return CallResult{}, err
	}
	defer resp.Body.Close()

	res := CallResult{StartedAt: started, StatusCode: resp.StatusCode}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return res, errors.New(readErrorBody(resp))
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if !req.Stream || strings.Contains(ct, "application/json") {
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return res, err
		}
		var parsed struct {
			Model   string `json:"model"`
			Choices []struct {
				Message struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens            int `json:"prompt_tokens"`
				CompletionTokens        int `json:"completion_tokens"`
				TotalTokens             int `json:"total_tokens"`
				CompletionTokensDetails struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return res, err
		}
		now := time.Now()
		ev := StreamEvent{At: now, ReturnedModel: parsed.Model, Done: true}
		if len(parsed.Choices) > 0 {
			ev.TextDelta = parsed.Choices[0].Message.Content
			if parsed.Choices[0].Message.ReasoningContent != "" {
				ev.ThinkingDelta = parsed.Choices[0].Message.ReasoningContent
			} else {
				ev.ThinkingDelta = parsed.Choices[0].Message.Reasoning
			}
		}
		ev.Usage = &Usage{
			InputTokens:     parsed.Usage.PromptTokens,
			OutputTokens:    parsed.Usage.CompletionTokens,
			ReasoningTokens: parsed.Usage.CompletionTokensDetails.ReasoningTokens,
			TotalTokens:     parsed.Usage.TotalTokens,
		}
		recordDelta(&res, ev, onEvent)
		res.CompletedAt = now
		res.Duration = now.Sub(started)
		return res, nil
	}

	err = scanSSE(resp.Body, func(_, data string) bool {
		if data == "[DONE]" {
			return false
		}
		var chunk struct {
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					ReasoningContent string `json:"reasoning_content"`
					Reasoning        string `json:"reasoning"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens            int `json:"prompt_tokens"`
				CompletionTokens        int `json:"completion_tokens"`
				TotalTokens             int `json:"total_tokens"`
				CompletionTokensDetails struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			return true
		}
		ev := StreamEvent{At: time.Now(), ReturnedModel: chunk.Model}
		if len(chunk.Choices) > 0 {
			d := chunk.Choices[0].Delta
			ev.TextDelta = d.Content
			if d.ReasoningContent != "" {
				ev.ThinkingDelta = d.ReasoningContent
			} else if d.Reasoning != "" {
				ev.ThinkingDelta = d.Reasoning
			}
		}
		if chunk.Usage != nil {
			ev.Usage = &Usage{
				InputTokens:     chunk.Usage.PromptTokens,
				OutputTokens:    chunk.Usage.CompletionTokens,
				ReasoningTokens: chunk.Usage.CompletionTokensDetails.ReasoningTokens,
				TotalTokens:     chunk.Usage.TotalTokens,
			}
		}
		recordDelta(&res, ev, onEvent)
		return true
	})

	res.CompletedAt = time.Now()
	res.Duration = res.CompletedAt.Sub(started)
	if onEvent != nil {
		onEvent(StreamEvent{Done: true, At: res.CompletedAt})
	}
	return res, err
}
