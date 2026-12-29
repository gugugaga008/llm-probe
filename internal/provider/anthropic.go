package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

func (c *Client) callAnthropic(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	endpoint := ResolveChatEndpoint(cfg.BaseURL, ProtoAnthropic, cfg.ChatPath)
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}

	payload := map[string]any{
		"model":      req.Model,
		"max_tokens": maxTokens,
		"stream":     req.Stream,
		"messages": []map[string]any{
			{"role": "user", "content": req.Prompt},
		},
	}
	if strings.TrimSpace(req.System) != "" {
		payload["system"] = req.System
	}
	if req.Temperature != nil && (req.Effort == "" || req.Effort == "default" || req.Effort == "off") {
		payload["temperature"] = *req.Temperature
	}

	switch req.Effort {
	case "off":
		payload["thinking"] = map[string]any{"type": "disabled"}
	case "low":
		budget := 1024
		if maxTokens <= budget {
			maxTokens = budget + 1024
			payload["max_tokens"] = maxTokens
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	case "medium":
		budget := 4096
		if maxTokens <= budget {
			maxTokens = budget + 2048
			payload["max_tokens"] = maxTokens
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	case "high":
		budget := 12000
		if maxTokens <= budget {
			maxTokens = budget + 4096
			payload["max_tokens"] = maxTokens
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	case "xhigh":
		budget := 24000
		if maxTokens <= budget {
			maxTokens = budget + 4096
			payload["max_tokens"] = maxTokens
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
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
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"content"`
			Usage struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return res, err
		}
		var textBuf, thinkBuf strings.Builder
		for _, block := range parsed.Content {
			switch block.Type {
			case "thinking":
				thinkBuf.WriteString(block.Thinking)
			case "text":
				textBuf.WriteString(block.Text)
			}
		}
		now := time.Now()
		recordDelta(&res, StreamEvent{
			At:            now,
			ReturnedModel: parsed.Model,
			ThinkingDelta: thinkBuf.String(),
			TextDelta:     textBuf.String(),
			Usage: &Usage{
				InputTokens:  parsed.Usage.InputTokens,
				OutputTokens: parsed.Usage.OutputTokens,
				TotalTokens:  parsed.Usage.InputTokens + parsed.Usage.OutputTokens,
			},
			Done: true,
		}, onEvent)
		res.CompletedAt = now
		res.Duration = now.Sub(started)
		return res, nil
	}

	err = scanSSE(resp.Body, func(eventName, data string) bool {
		var obj struct {
			Type    string `json:"type"`
			Message *struct {
				Model string `json:"model"`
				Usage *struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta *struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				Thinking string `json:"thinking"`
			} `json:"delta"`
			Usage *struct {
				InputTokens  int `json:"input_tokens"`
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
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
		case "message_start":
			if obj.Message != nil {
				ev.ReturnedModel = obj.Message.Model
				if obj.Message.Usage != nil {
					ev.Usage = &Usage{
						InputTokens:  obj.Message.Usage.InputTokens,
						OutputTokens: obj.Message.Usage.OutputTokens,
					}
				}
			}
		case "content_block_delta":
			if obj.Delta != nil {
				if obj.Delta.Type == "thinking_delta" {
					ev.ThinkingDelta = obj.Delta.Thinking
				} else if obj.Delta.Type == "text_delta" {
					ev.TextDelta = obj.Delta.Text
				}
			}
		case "message_delta":
			if obj.Usage != nil {
				ev.Usage = &Usage{
					InputTokens:  obj.Usage.InputTokens,
					OutputTokens: obj.Usage.OutputTokens,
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
