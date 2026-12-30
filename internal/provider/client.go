package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
)

var ErrEmptyStream = errors.New("provider returned an empty stream")

// Client dispatches direct HTTP requests to any supported protocol.
type Client struct {
	HTTP        *http.Client
	Logger      *logger.Logger
	proxyMu     sync.RWMutex
	proxyCfg    ProxyConfig
	proxyParsed *url.URL
	limit       chan struct{}
	onUsage     func(Usage)
}

func (client *Client) WithCallScope(maxConcurrent int, onUsage func(Usage)) *Client {
	scoped := &Client{HTTP: client.HTTP, Logger: client.Logger, onUsage: onUsage}
	if maxConcurrent > 0 {
		scoped.limit = make(chan struct{}, maxConcurrent)
	}
	return scoped
}

func (client *Client) ChatTurn(ctx context.Context, cfg ChannelConfig, req ChatRequest, options TurnOptions) (CallResult, error) {
	req.Stream = false
	if options.AudioWAV != nil {
		req.AudioWAV = options.AudioWAV
	}
	req.turn = &options
	return client.StreamChat(ctx, cfg, req, nil)
}

func NewClient() *Client {
	c := &Client{
		proxyCfg: ProxyConfig{
			Mode:     "auto",
			Detected: []ProxyCandidate{},
		},
	}
	var tr *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = base.Clone()
	} else {
		tr = &http.Transport{
			ForceAttemptHTTP2:     true,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
	}
	tr.Proxy = c.resolveProxy
	tr.MaxIdleConns = 100
	tr.MaxIdleConnsPerHost = 20
	tr.IdleConnTimeout = 90 * time.Second
	c.HTTP = &http.Client{
		Transport: tr,
	}
	return c
}

// StreamChat sends a direct request using the channel's configured protocol,
// invoking onEvent for each SSE delta as it arrives.
func (c *Client) StreamChat(ctx context.Context, cfg ChannelConfig, req ChatRequest, onEvent func(StreamEvent)) (CallResult, error) {
	if c.limit != nil {
		select {
		case c.limit <- struct{}{}:
			defer func() { <-c.limit }()
		case <-ctx.Done():
			return CallResult{}, ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout())
	defer cancel()

	endpoint := ResolveChatEndpoint(cfg.BaseURL, cfg.Proto, cfg.ChatPath)
	t0 := time.Now()
	var res CallResult
	var err error
	switch cfg.Proto {
	case ProtoResponses:
		res, err = c.callResponses(ctx, cfg, req, onEvent)
	case ProtoAnthropic:
		if len(req.AudioWAV) > 0 {
			return CallResult{}, errors.New("当前 Anthropic Messages 协议不支持原生 WAV 输入")
		}
		res, err = c.callAnthropic(ctx, cfg, req, onEvent)
	default:
		res, err = c.callOpenAI(ctx, cfg, req, onEvent)
	}
	durMs := time.Since(t0).Milliseconds()
	if c.onUsage != nil {
		c.onUsage(res.Usage)
	}
	meta := map[string]any{
		"proto":    cfg.Proto,
		"endpoint": logger.Redact(endpoint, cfg.APIKey),
		"model":    req.Model,
		"status":   res.StatusCode,
		"ms":       durMs,
		"effort":   req.Effort,
	}
	if err != nil {
		if ctx.Err() != nil && strings.Contains(err.Error(), "context canceled") {
			c.Logger.Info("http", fmt.Sprintf("请求已取消/早停 %s (%dms)", req.Model, durMs), meta)
		} else {
			message := logger.Redact(err.Error(), cfg.APIKey)
			meta["error"] = message
			c.Logger.Error("http", fmt.Sprintf("请求失败 %s: %s", req.Model, message), meta)
		}
	} else {
		c.Logger.Info("http", fmt.Sprintf("HTTP %d %s (%dms)", res.StatusCode, req.Model, durMs), meta)
	}
	return res, err
}

type parseFrame func(res *CallResult, event string, data []byte, streaming bool) (StreamEvent, error)

func providerError(event string, data []byte) error {
	var detail struct {
		Message  string
		Error    json.RawMessage
		Response *struct{ Error json.RawMessage }
	}
	_ = json.Unmarshal(data, &detail)
	if detail.Response != nil && detail.Response.Error != nil {
		detail.Error = detail.Response.Error
	}
	if len(detail.Error) > 0 {
		var nested struct{ Message string }
		if json.Unmarshal(detail.Error, &nested) == nil && nested.Message != "" {
			detail.Message = nested.Message
		} else if detail.Message == "" {
			detail.Message = string(detail.Error)
		}
	}
	if detail.Message == "" {
		detail.Message = string(data)
	}
	return fmt.Errorf("provider %s: %.400s", event, detail.Message)
}

var parameterName = regexp.MustCompile(`[a-z0-9_]+`)

func unsupportedParameter(message, name string) bool {
	type rejection struct{ Param, Code, Message string }
	var body struct {
		rejection
		Error rejection
	}
	if json.Unmarshal([]byte(message), &body) == nil {
		detail := body.Error
		if detail == (rejection{}) {
			detail = body.rejection
		}
		if detail.Param != "" && detail.Param != name {
			return false
		}
		if detail != (rejection{}) {
			message = detail.Param + " " + detail.Code + " " + detail.Message
		}
	}
	if strings.Contains(message, "unsupported_value") || strings.Contains(message, "unsupported value") || !slices.Contains(parameterName.FindAllString(message, -1), name) {
		return false
	}
	for _, marker := range []string{"unsupported", "not supported", "does not support", "not allowed", "unknown parameter", "unknown field", "unknown argument", "unknown_parameter", "unknown_field", "unrecognized", "unexpected keyword", "unexpected field", "not permitted", "extra_forbidden", "不支持", "未知参数"} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func (client *Client) sendChat(ctx context.Context, cfg ChannelConfig, req ChatRequest, payload map[string]any, parse parseFrame, onEvent func(StreamEvent)) (res CallResult, err error) {
	endpoint := ResolveChatEndpoint(cfg.BaseURL, cfg.Proto, cfg.ChatPath)
	defer func() {
		res.CompletedAt = time.Now()
		res.Duration = res.CompletedAt.Sub(res.StartedAt)
	}()
	var resp *http.Response
	for {
		httpReq, requestErr := client.newRequest(ctx, http.MethodPost, endpoint, payload, cfg)
		res.StartedAt = time.Now()
		if requestErr != nil {
			return res, requestErr
		}
		resp, err = client.HTTP.Do(httpReq)
		if err != nil {
			return res, err
		}
		if resp.StatusCode != http.StatusBadRequest {
			break
		}
		message := readErrorDetail(resp)
		resp.Body.Close()
		detail := strings.ToLower(message)
		if cfg.Proto != ProtoAnthropic && retryOpenAIParameter(payload, detail) {
			res.CacheKeyRejected = req.PromptCacheKey != "" && payload["prompt_cache_key"] == nil
			continue
		}
		res.StopUnsupported = len(req.Stop) > 0 && (unsupportedParameter(detail, "stop") || unsupportedParameter(detail, "stop_sequences"))
		err = errors.New(formatHTTPError(resp, message))
		break
	}
	res.StatusCode = resp.StatusCode
	if onEvent != nil {
		onEvent(StreamEvent{StatusCode: resp.StatusCode, At: time.Now()})
	}
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return res, errors.New(readErrorBody(resp))
	}
	if !req.Stream || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "application/json") {
		raw, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return res, readErr
		}
		ev, parseErr := parse(&res, "", raw, false)
		if parseErr != nil {
			res.InvalidFrame = true
			recordDelta(&res, ev, nil)
			return res, parseErr
		}
		ev.Done = true
		recordDelta(&res, ev, onEvent)
		return res, nil
	}
	var frameErr error
	err = scanSSE(resp.Body, func(event, data string) bool {
		res.StreamedEvents++
		if data == "[DONE]" && cfg.Proto != ProtoAnthropic && event != "error" && event != "response.failed" {
			res.SawDone = true
			return false
		}
		ev, parseErr := parse(&res, event, []byte(data), true)
		if parseErr != nil {
			res.InvalidFrame = true
			recordDelta(&res, ev, nil)
			frameErr = parseErr
			return false
		}
		recordDelta(&res, ev, onEvent)
		return !res.SawDone
	})
	if frameErr != nil {
		err = frameErr
	}
	if err == nil && res.Text == "" && res.ThinkingText == "" && len(res.ToolCalls) == 0 && res.Usage.OutputTokens <= 0 {
		res.InvalidFrame = true
		err = ErrEmptyStream
	}
	if onEvent != nil {
		onEvent(StreamEvent{Done: res.SawDone, StatusCode: res.StatusCode, At: time.Now()})
	}
	return res, err
}

func (res *CallResult) frame(id, object, reason string) {
	if id != "" {
		if res.ResponseID != "" && res.ResponseID != id {
			res.InvalidFrame = true
		}
		res.ResponseID = id
	}
	if object != "" {
		if res.ObjectType != "" && res.ObjectType != object {
			res.InvalidFrame = true
		}
		res.ObjectType = object
	}
	if reason != "" {
		res.FinishReason = reason
	}
}

func (res *CallResult) cached(count *int) int {
	if count == nil {
		return 0
	}
	res.CacheReported = true
	return *count
}

func (c *Client) newRequest(ctx context.Context, method, endpoint string, body any, cfg ChannelConfig) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("Accept", "text/event-stream, application/json")
	httpReq.Header.Set("User-Agent", "ModelLens/1.0")

	if cfg.Proto == ProtoAnthropic {
		httpReq.Header.Set("anthropic-version", "2023-06-01")
		if cfg.APIKey != "" {
			if cfg.AuthMode == "bearer" {
				httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
			} else {
				httpReq.Header.Set("x-api-key", cfg.APIKey)
			}
		}
	} else {
		if cfg.APIKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		}
	}

	for k, v := range cfg.CustomHeaders {
		if strings.TrimSpace(k) != "" {
			httpReq.Header.Set(k, v)
		}
	}
	return httpReq, nil
}

func readErrorBody(resp *http.Response) string {
	return formatHTTPError(resp, readErrorDetail(resp))
}

func readErrorDetail(resp *http.Response) string {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(body))
}

func formatHTTPError(resp *http.Response, msg string) string {
	ctx := ""
	if resp.Request != nil && resp.Request.URL != nil {
		ctx = fmt.Sprintf(" (%s %s)", resp.Request.Method, resp.Request.URL.String())
	}
	if msg == "" {
		return fmt.Sprintf("HTTP %d%s", resp.StatusCode, ctx)
	}
	if len(msg) > 400 {
		msg = msg[:400] + "…"
	}
	return fmt.Sprintf("HTTP %d%s: %s", resp.StatusCode, ctx, msg)
}

func scanSSE(r io.Reader, handle func(eventName, data string) bool) error {
	scanner := bufio.NewScanner(r)
	// Allow large SSE data frames (e.g., big SVG chunks or reasoning summaries)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 4*1024*1024)

	var eventName string
	var dataLines []string

	flush := func() bool {
		if len(dataLines) == 0 {
			eventName = ""
			return true
		}
		data := strings.Join(dataLines, "\n")
		ev := eventName
		eventName = ""
		dataLines = dataLines[:0]
		return handle(ev, data)
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if !flush() {
				return nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	flush()
	return nil
}

func recordDelta(res *CallResult, ev StreamEvent, onEvent func(StreamEvent)) {
	ev.StatusCode = res.StatusCode
	now := ev.At
	if now.IsZero() {
		now = time.Now()
		ev.At = now
	}
	if ev.ReturnedModel != "" && res.ReturnedModel == "" {
		res.ReturnedModel = ev.ReturnedModel
	}
	if ev.ThinkingDelta != "" {
		if res.FirstThinkAt.IsZero() {
			res.FirstThinkAt = now
		}
		res.ThinkingText += ev.ThinkingDelta
		res.ChunkTimes = append(res.ChunkTimes, now)
	}
	if ev.TextDelta != "" {
		if res.FirstTextAt.IsZero() {
			res.FirstTextAt = now
		}
		res.Text += ev.TextDelta
		res.ChunkTimes = append(res.ChunkTimes, now)
	}
	if ev.Usage != nil {
		if ev.Usage.InputTokens != 0 {
			res.Usage.InputTokens = ev.Usage.InputTokens
		}
		if ev.Usage.OutputTokens != 0 {
			res.Usage.OutputTokens = ev.Usage.OutputTokens
		}
		if ev.Usage.ReasoningTokens != 0 {
			res.Usage.ReasoningTokens = ev.Usage.ReasoningTokens
		}
		if ev.Usage.TotalTokens != 0 {
			res.Usage.TotalTokens = ev.Usage.TotalTokens
		}
		if ev.Usage.CachedTokens != 0 || res.CacheReported {
			res.Usage.CachedTokens = ev.Usage.CachedTokens
		}
		if ev.Usage.CacheWriteTokens != 0 {
			res.Usage.CacheWriteTokens = ev.Usage.CacheWriteTokens
		}
	}
	if onEvent != nil {
		onEvent(ev)
	}
}
