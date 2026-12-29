package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

func (c *Client) callResponses(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	endpoint := ResolveChatEndpoint(cfg.BaseURL, ProtoResponses, cfg.ChatPath)
	payload := map[string]any{
		"model":  req.Model,
		"input":  req.Prompt,
		"stream": req.Stream,
	}
	if strings.TrimSpace(req.System) != "" {
		payload["instructions"] = req.System
	}
	if req.MaxTokens > 0 {
		payload["max_output_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}

	switch req.Effort {
	case "off":
		payload["reasoning"] = map[string]any{"effort": "none"}
	case "low", "medium", "high", "xhigh":
		payload["reasoning"] = map[string]any{"effort": req.Effort}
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
			Model  string `json:"model"`
			Output []struct {
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				Summary []struct {
					Text string `json:"text"`
				} `json:"summary"`
			} `json:"output"`
			Usage struct {
				InputTokens         int `json:"input_tokens"`
				OutputTokens        int `json:"output_tokens"`
				TotalTokens         int `json:"total_tokens"`
				OutputTokensDetails struct {
					ReasoningTokens int `json:"reasoning_tokens"`
				} `json:"output_tokens_details"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return res, err
		}
		now := time.Now()
		var textBuf, thinkBuf strings.Builder
		for _, item := range parsed.Output {
			for _, part := range item.Content {
				if part.Text != "" {
					textBuf.WriteString(part.Text)
				}
			}
			for _, s := range item.Summary {
				if s.Text != "" {
					thinkBuf.WriteString(s.Text)
				}
			}
		}
		recordDelta(&res, StreamEvent{
			At:            now,
			ReturnedModel: parsed.Model,
			ThinkingDelta: thinkBuf.String(),
			TextDelta:     textBuf.String(),
			Usage: &Usage{
				InputTokens:     parsed.Usage.InputTokens,
				OutputTokens:    parsed.Usage.OutputTokens,
				ReasoningTokens: parsed.Usage.OutputTokensDetails.ReasoningTokens,
				TotalTokens:     parsed.Usage.TotalTokens,
			},
			Done: true,
		}, onEvent)
		res.CompletedAt = now
		res.Duration = now.Sub(started)
		return res, nil
	}

	err = scanSSE(resp.Body, func(eventName, data string) bool {
		if data == "[DONE]" {
			return false
		}
		var obj struct {
			Type     string `json:"type"`
			Delta    string `json:"delta"`
			Text     string `json:"text"`
			Response *struct {
				Model string `json:"model"`
				Usage *struct {
					InputTokens         int `json:"input_tokens"`
					OutputTokens        int `json:"output_tokens"`
					TotalTokens         int `json:"total_tokens"`
					OutputTokensDetails struct {
						ReasoningTokens int `json:"reasoning_tokens"`
					} `json:"output_tokens_details"`
				} `json:"usage"`
			} `json:"response"`
		}
		if json.Unmarshal([]byte(data), &obj) != nil {
			return true
		}
		evType := obj.Type
		if evType == "" {
			evType = eventName
		}

		ev := StreamEvent{At: time.Now()}
		switch evType {
		case "response.created", "response.in_progress":
			if obj.Response != nil {
				ev.ReturnedModel = obj.Response.Model
			}
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			ev.ThinkingDelta = obj.Delta
		case "response.output_text.delta":
			ev.TextDelta = obj.Delta
		case "response.completed", "response.done":
			if obj.Response != nil {
				ev.ReturnedModel = obj.Response.Model
				if obj.Response.Usage != nil {
					ev.Usage = &Usage{
						InputTokens:     obj.Response.Usage.InputTokens,
						OutputTokens:    obj.Response.Usage.OutputTokens,
						ReasoningTokens: obj.Response.Usage.OutputTokensDetails.ReasoningTokens,
						TotalTokens:     obj.Response.Usage.TotalTokens,
					}
				}
			}
		}
		if ev.ReturnedModel != "" || ev.ThinkingDelta != "" || ev.TextDelta != "" || ev.Usage != nil {
			recordDelta(&res, ev, onEvent)
		}
		return true
	})

	res.CompletedAt = time.Now()
	res.Duration = res.CompletedAt.Sub(started)
	if onEvent != nil {
		onEvent(StreamEvent{Done: true, At: res.CompletedAt})
	}
	return res, err
}
