package provider

import (
	"encoding/base64"
	"time"
)

const (
	ProtoOpenAI    = "openai"
	ProtoResponses = "responses"
	ProtoAnthropic = "anthropic"
)

// ChannelConfig holds the direct HTTP connection settings for a single API source.
type ChannelConfig struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Brand         string            `json:"brand"`
	Proto         string            `json:"proto"` // openai | responses | anthropic
	BaseURL       string            `json:"baseUrl"`
	APIKey        string            `json:"apiKey"`
	AuthMode      string            `json:"authMode"` // x-api-key | bearer (anthropic)
	TimeoutSec    int               `json:"timeoutSec"`
	CustomHeaders map[string]string `json:"customHeaders,omitempty"`
	ModelsPath    string            `json:"modelsPath,omitempty"`
	ChatPath      string            `json:"chatPath,omitempty"`
}

func (c ChannelConfig) Timeout() time.Duration {
	if c.TimeoutSec <= 0 {
		return 60 * time.Second
	}
	return time.Duration(c.TimeoutSec) * time.Second
}

// ChatRequest describes a direct, harness-free LLM API request.
type ChatRequest struct {
	Model          string   `json:"model"`
	Prompt         string   `json:"prompt"`
	System         string   `json:"system,omitempty"`
	Effort         string   `json:"effort,omitempty"` // default | off | low | medium | high | xhigh
	MaxTokens      int      `json:"maxTokens,omitempty"`
	Temperature    *float64 `json:"temperature,omitempty"`
	Stream         bool     `json:"stream"`
	Stop           []string `json:"stop,omitempty"`
	CacheControl   bool     `json:"cacheControl,omitempty"`
	PromptCacheKey string   `json:"promptCacheKey,omitempty"`
	AudioWAV       []byte   `json:"-"`
	turn           *TurnOptions
}

type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

type ToolResult struct {
	Call   ToolCall
	Output string
}

type TurnOptions struct {
	AudioWAV   []byte
	History    []Exchange
	JSONSchema map[string]any
	Tool       *Tool
	Results    []ToolResult
}

type Exchange struct {
	Prompt string `json:"prompt"`
	Reply  string `json:"reply"`
}

func (req ChatRequest) messages(messages []map[string]any, textType string) []map[string]any {
	if req.turn != nil {
		for _, exchange := range req.turn.History {
			messages = append(messages, map[string]any{"role": "user", "content": exchange.Prompt}, map[string]any{"role": "assistant", "content": exchange.Reply})
		}
	}
	var content any = req.Prompt
	if len(req.AudioWAV) > 0 {
		content = []map[string]any{
			{"type": textType, "text": req.Prompt},
			{"type": "input_audio", "input_audio": map[string]string{"format": "wav", "data": base64.StdEncoding.EncodeToString(req.AudioWAV)}},
		}
	}
	return append(messages, map[string]any{"role": "user", "content": content})
}

// Usage captures normalized token counts returned by any of the 3 protocols.
type Usage struct {
	InputTokens      int `json:"inputTokens"`
	OutputTokens     int `json:"outputTokens"`
	ReasoningTokens  int `json:"reasoningTokens"`
	TotalTokens      int `json:"totalTokens"`
	CachedTokens     int `json:"cachedTokens"`
	CacheWriteTokens int `json:"cacheWriteTokens"`
}

func (usage *Usage) Add(other Usage) {
	usage.InputTokens += other.InputTokens
	usage.OutputTokens += other.OutputTokens
	usage.TotalTokens += other.TotalTokens
	usage.ReasoningTokens += other.ReasoningTokens
	usage.CachedTokens += other.CachedTokens
	usage.CacheWriteTokens += other.CacheWriteTokens
}

// StreamEvent represents a parsed SSE event emitted while streaming.
type StreamEvent struct {
	StatusCode    int
	ThinkingDelta string
	TextDelta     string
	ReturnedModel string
	Usage         *Usage
	Done          bool
	At            time.Time
}

// CallResult summarizes a completed streaming or non-streaming call.
type CallResult struct {
	ResponseID       string        `json:"responseId"`
	ObjectType       string        `json:"objectType"`
	FinishReason     string        `json:"finishReason"`
	SawDone          bool          `json:"sawDone"`
	StreamedEvents   int           `json:"streamedEvents"`
	InvalidFrame     bool          `json:"invalidFrame"`
	CacheReported    bool          `json:"cacheReported"`
	CacheKeyRejected bool          `json:"-"`
	StopUnsupported  bool          `json:"-"`
	ToolCalls        []ToolCall    `json:"toolCalls,omitempty"`
	ThinkingText     string        `json:"thinkingText"`
	Text             string        `json:"text"`
	ReturnedModel    string        `json:"returnedModel"`
	Usage            Usage         `json:"usage"`
	StartedAt        time.Time     `json:"startedAt"`
	FirstThinkAt     time.Time     `json:"firstThinkAt"`
	FirstTextAt      time.Time     `json:"firstTextAt"`
	CompletedAt      time.Time     `json:"completedAt"`
	ChunkTimes       []time.Time   `json:"chunkTimes"`
	StatusCode       int           `json:"statusCode"`
	Duration         time.Duration `json:"duration"`
}

// ProtocolProbeResult reports whether a specific protocol endpoint responded successfully.
type ProtocolProbeResult struct {
	Proto      string `json:"proto"`
	OK         bool   `json:"ok"`
	StatusCode int    `json:"statusCode"`
	LatencyMs  int64  `json:"latencyMs"`
	Endpoint   string `json:"endpoint"`
	Error      string `json:"error,omitempty"`
}

// ModelTestResult reports connectivity for a single model ID.
type ModelTestResult struct {
	Model         string `json:"model"`
	OK            bool   `json:"ok"`
	LatencyMs     int64  `json:"latencyMs"`
	ReturnedModel string `json:"returnedModel,omitempty"`
	Error         string `json:"error,omitempty"`
}
