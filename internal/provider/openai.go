package provider

import (
	"context"
	"encoding/json"
	"strings"
)

func (client *Client) callOpenAI(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	messages := []map[string]any{}
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.System})
	}
	messages = req.messages(messages, "text")
	payload := map[string]any{"model": req.Model, "stream": req.Stream}
	if req.Stream {
		payload["stream_options"] = map[string]any{"include_usage": true}
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.PromptCacheKey != "" {
		payload["prompt_cache_key"] = req.PromptCacheKey
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if len(req.Stop) > 0 {
		payload["stop"] = req.Stop
	}
	switch req.Effort {
	case "low", "medium", "high":
		payload["reasoning_effort"] = req.Effort
	case "xhigh":
		payload["reasoning_effort"] = "high"
	case "off":
		payload["reasoning_effort"] = "minimal"
	}
	if turn := req.turn; turn != nil {
		if turn.JSONSchema != nil {
			payload["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "answer", "strict": true, "schema": turn.JSONSchema}}
		}
		if tool := turn.Tool; tool != nil {
			payload["tools"] = []map[string]any{{"type": "function", "function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters, "strict": true}}}
			if len(turn.Results) == 0 {
				payload["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": tool.Name}}
			}
		}
		for _, result := range turn.Results {
			call := result.Call
			calls := []map[string]any{{"id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": call.Arguments}}}
			messages = append(messages, map[string]any{"role": "assistant", "tool_calls": calls}, map[string]any{"role": "tool", "tool_call_id": call.ID, "content": result.Output})
		}
	}
	payload["messages"] = messages
	return client.sendChat(ctx, cfg, req, payload, parseOpenAI, onEvent)
}

func retryOpenAIParameter(payload map[string]any, message string) bool {
	if limit, exists := payload["max_tokens"]; exists && strings.Contains(message, "max_completion_tokens") {
		delete(payload, "max_tokens")
		payload["max_completion_tokens"] = limit
		return true
	}
	if _, exists := payload["prompt_cache_key"]; exists && unsupportedParameter(message, "prompt_cache_key") {
		delete(payload, "prompt_cache_key")
		return true
	}
	return false
}

type chatMessage struct {
	Content          string
	ReasoningContent string `json:"reasoning_content"`
	Reasoning        string
	ToolCalls        []struct {
		ID       string
		Type     string
		Function struct{ Name, Arguments string }
	} `json:"tool_calls"`
}

func parseOpenAI(res *CallResult, event string, data []byte, streaming bool) (StreamEvent, error) {
	var chunk struct {
		ID, Object, Model, Type string
		Error                   *json.RawMessage
		Choices                 []struct {
			Message, Delta chatMessage
			FinishReason   string `json:"finish_reason"`
		}
		Usage *struct {
			Prompt        int `json:"prompt_tokens"`
			Completion    int `json:"completion_tokens"`
			Total         int `json:"total_tokens"`
			PromptDetails struct {
				Cached *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			CompletionDetails struct {
				Reasoning int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		}
	}
	if err := json.Unmarshal(data, &chunk); err != nil {
		return StreamEvent{}, err
	}
	ev := StreamEvent{ReturnedModel: chunk.Model}
	res.frame(chunk.ID, chunk.Object, "")
	if len(chunk.Choices) > 0 {
		choice := chunk.Choices[0]
		res.frame("", "", choice.FinishReason)
		message := choice.Message
		if streaming {
			message = choice.Delta
		}
		ev.TextDelta = message.Content
		ev.ThinkingDelta = message.ReasoningContent
		if ev.ThinkingDelta == "" {
			ev.ThinkingDelta = message.Reasoning
		}
		for _, tool := range message.ToolCalls {
			if tool.Type == "function" {
				res.ToolCalls = append(res.ToolCalls, ToolCall{ID: tool.ID, Name: tool.Function.Name, Arguments: tool.Function.Arguments})
			}
		}
	} else if chunk.Usage == nil {
		res.InvalidFrame = true
	}
	if usage := chunk.Usage; usage != nil {
		ev.Usage = &Usage{InputTokens: usage.Prompt, OutputTokens: usage.Completion, ReasoningTokens: usage.CompletionDetails.Reasoning, TotalTokens: usage.Total, CachedTokens: res.cached(usage.PromptDetails.Cached)}
	}
	if event == "error" || chunk.Type == "error" || chunk.Error != nil || res.FinishReason == "error" {
		return ev, providerError("error", data)
	}
	return ev, nil
}
