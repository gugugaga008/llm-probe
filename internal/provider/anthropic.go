package provider

import (
	"context"
	"encoding/json"
	"strings"
)

func (client *Client) callAnthropic(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	payload := map[string]any{"model": req.Model, "stream": req.Stream, "max_tokens": maxTokens}
	messages := []map[string]any{{"role": "user", "content": req.Prompt}}
	if strings.TrimSpace(req.System) != "" {
		payload["system"] = req.System
		if req.CacheControl {
			payload["system"] = []map[string]any{{"type": "text", "text": req.System, "cache_control": map[string]string{"type": "ephemeral"}}}
		}
	}
	if len(req.Stop) > 0 {
		payload["stop_sequences"] = req.Stop
	}
	if req.Temperature != nil && (req.Effort == "" || req.Effort == "default" || req.Effort == "off") {
		payload["temperature"] = *req.Temperature
	}
	var budget, extra int
	switch req.Effort {
	case "off":
		payload["thinking"] = map[string]string{"type": "disabled"}
	case "low":
		budget, extra = 1024, 1024
	case "medium":
		budget, extra = 4096, 2048
	case "high":
		budget, extra = 12000, 4096
	case "xhigh":
		budget, extra = 24000, 4096
	}
	if budget > 0 {
		if maxTokens <= budget {
			payload["max_tokens"] = budget + extra
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	}
	if turn := req.turn; turn != nil {
		if turn.JSONSchema != nil {
			payload["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": turn.JSONSchema}}
		}
		if tool := turn.Tool; tool != nil {
			payload["tools"] = []map[string]any{{"name": tool.Name, "description": tool.Description, "input_schema": tool.Parameters}}
			if len(turn.Results) == 0 {
				payload["tool_choice"] = map[string]string{"type": "tool", "name": tool.Name}
			}
		}
		for _, result := range turn.Results {
			call := result.Call
			use := []map[string]any{{"type": "tool_use", "id": call.ID, "name": call.Name, "input": json.RawMessage(call.Arguments)}}
			reply := []map[string]any{{"type": "tool_result", "tool_use_id": call.ID, "content": result.Output}}
			messages = append(messages, map[string]any{"role": "assistant", "content": use}, map[string]any{"role": "user", "content": reply})
		}
	}
	payload["messages"] = messages
	return client.sendChat(ctx, cfg, req, payload, parseAnthropic, onEvent)
}

type anthropicUsage struct {
	Input  *int `json:"input_tokens"`
	Output *int `json:"output_tokens"`
	Read   *int `json:"cache_read_input_tokens"`
	Write  *int `json:"cache_creation_input_tokens"`
}

func (usage anthropicUsage) normalized(res *CallResult) *Usage {
	counts := res.Usage
	uncached := counts.InputTokens - counts.CachedTokens - counts.CacheWriteTokens
	if usage.Input != nil {
		uncached = *usage.Input
	}
	if usage.Output != nil {
		counts.OutputTokens = *usage.Output
	}
	if usage.Read != nil {
		counts.CachedTokens = res.cached(usage.Read)
	}
	if usage.Write != nil {
		counts.CacheWriteTokens = *usage.Write
	}
	counts.InputTokens = uncached + counts.CachedTokens + counts.CacheWriteTokens
	counts.TotalTokens = counts.InputTokens + counts.OutputTokens
	return &counts
}

type anthropicBody struct {
	ID, Type, Model string
	Error           *json.RawMessage
	StopReason      string `json:"stop_reason"`
	Usage           *anthropicUsage
	Content         []struct {
		Type, Text, Thinking, ID, Name string
		Input                          json.RawMessage
	}
}

func parseAnthropic(res *CallResult, event string, data []byte, streaming bool) (StreamEvent, error) {
	var ev StreamEvent
	var body anthropicBody
	if streaming {
		var frame struct {
			Type    string
			Error   *json.RawMessage
			Message anthropicBody
			Delta   struct {
				Type, Text, Thinking string
				StopReason           string `json:"stop_reason"`
			}
			Usage *anthropicUsage
		}
		if err := json.Unmarshal(data, &frame); err != nil {
			return ev, err
		}
		if event == "error" || frame.Type == "error" || frame.Error != nil {
			return ev, providerError("error", data)
		}
		if frame.Type != "" {
			event = frame.Type
		}
		switch event {
		case "message_start":
			body = frame.Message
		case "content_block_delta":
			if frame.Delta.Type == "thinking_delta" {
				ev.ThinkingDelta = frame.Delta.Thinking
			}
			if frame.Delta.Type == "text_delta" {
				ev.TextDelta = frame.Delta.Text
			}
		case "message_delta":
			body.Usage = frame.Usage
			body.StopReason = frame.Delta.StopReason
		case "message_stop":
			res.SawDone = true
		case "":
			res.InvalidFrame = true
		}
	} else if err := json.Unmarshal(data, &body); err != nil {
		return ev, err
	}
	res.frame(body.ID, body.Type, body.StopReason)
	ev.ReturnedModel = body.Model
	if body.Usage != nil {
		ev.Usage = body.Usage.normalized(res)
	}
	if body.Type == "error" || body.Error != nil {
		return ev, providerError("error", data)
	}
	for _, block := range body.Content {
		switch block.Type {
		case "text":
			ev.TextDelta += block.Text
		case "thinking":
			ev.ThinkingDelta += block.Thinking
		case "tool_use":
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: block.ID, Name: block.Name, Arguments: string(block.Input)})
		}
	}
	return ev, nil
}
