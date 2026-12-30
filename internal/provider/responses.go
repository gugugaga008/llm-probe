package provider

import (
	"context"
	"encoding/json"
	"strings"
)

func (client *Client) callResponses(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	payload := map[string]any{"model": req.Model, "input": req.Prompt, "stream": req.Stream}
	if strings.TrimSpace(req.System) != "" {
		payload["instructions"] = req.System
	}
	if req.MaxTokens > 0 {
		payload["max_output_tokens"] = req.MaxTokens
	}
	if req.PromptCacheKey != "" {
		payload["prompt_cache_key"] = req.PromptCacheKey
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
	if turn := req.turn; turn != nil || len(req.AudioWAV) > 0 {
		if turn == nil {
			turn = &TurnOptions{}
		}
		if turn.JSONSchema != nil {
			payload["text"] = map[string]any{"format": map[string]any{"type": "json_schema", "name": "answer", "strict": true, "schema": turn.JSONSchema}}
		}
		if tool := turn.Tool; tool != nil {
			payload["tools"] = []map[string]any{{"type": "function", "name": tool.Name, "description": tool.Description, "parameters": tool.Parameters, "strict": true}}
			if len(turn.Results) == 0 {
				payload["tool_choice"] = map[string]any{"type": "function", "name": tool.Name}
			}
		}
		if len(req.AudioWAV) > 0 || len(turn.Results) > 0 || len(turn.History) > 0 {
			input := req.messages(nil, "input_text")
			for _, result := range turn.Results {
				call := result.Call
				input = append(input, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": call.Arguments}, map[string]any{"type": "function_call_output", "call_id": call.ID, "output": result.Output})
			}
			payload["input"] = input
		}
	}
	return client.sendChat(ctx, cfg, req, payload, parseResponses, onEvent)
}

type responseBody struct {
	ID, Object, Model, Status string
	Error                     *json.RawMessage
	IncompleteDetails         struct{ Reason string } `json:"incomplete_details"`
	Output                    []struct {
		Type, Name, Arguments string
		CallID                string `json:"call_id"`
		Content, Summary      []struct{ Text string }
	}
	Usage *struct {
		Input        int `json:"input_tokens"`
		Output       int `json:"output_tokens"`
		Total        int `json:"total_tokens"`
		InputDetails struct {
			Cached *int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
		OutputDetails struct {
			Reasoning int `json:"reasoning_tokens"`
		} `json:"output_tokens_details"`
	}
}

func parseResponses(res *CallResult, event string, data []byte, streaming bool) (StreamEvent, error) {
	var ev StreamEvent
	var body responseBody
	if streaming {
		var frame struct {
			Type, Delta string
			Response    *responseBody
			Error       *json.RawMessage
		}
		if err := json.Unmarshal(data, &frame); err != nil {
			return ev, err
		}
		if frame.Type != "" && event != "error" && event != "response.failed" {
			event = frame.Type
		}
		if frame.Error != nil {
			event = "error"
		}
		switch event {
		case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			ev.ThinkingDelta = frame.Delta
		case "response.output_text.delta":
			ev.TextDelta = frame.Delta
		case "response.completed", "response.done":
			res.SawDone = true
			res.FinishReason = "completed"
		case "response.incomplete":
			res.SawDone = true
		case "":
			res.InvalidFrame = true
		}
		if frame.Response != nil {
			body = *frame.Response
		}
	} else if err := json.Unmarshal(data, &body); err != nil {
		return ev, err
	}
	reason := body.Status
	if body.IncompleteDetails.Reason != "" {
		reason = body.IncompleteDetails.Reason
	}
	res.frame(body.ID, body.Object, reason)
	ev.ReturnedModel = body.Model
	if usage := body.Usage; usage != nil {
		ev.Usage = &Usage{InputTokens: usage.Input, OutputTokens: usage.Output, TotalTokens: usage.Total, ReasoningTokens: usage.OutputDetails.Reasoning, CachedTokens: res.cached(usage.InputDetails.Cached)}
	}
	if event == "response.failed" || event == "error" || body.Status == "failed" || body.Error != nil {
		return ev, providerError("response.failed", data)
	}
	if streaming && (!res.SawDone || res.Text != "" || res.ThinkingText != "") {
		return ev, nil
	}
	for _, item := range body.Output {
		if item.Type == "function_call" {
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: item.CallID, Name: item.Name, Arguments: item.Arguments})
		}
		for _, part := range item.Content {
			ev.TextDelta += part.Text
		}
		for _, part := range item.Summary {
			ev.ThinkingDelta += part.Text
		}
	}
	return ev, nil
}
