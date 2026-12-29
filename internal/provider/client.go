package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
)

// Client dispatches direct HTTP requests to any supported protocol.
type Client struct {
	HTTP        *http.Client
	Logger      *logger.Logger
	proxyMu     sync.RWMutex
	proxyCfg    ProxyConfig
	proxyParsed *url.URL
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
		res, err = c.callAnthropic(ctx, cfg, req, onEvent)
	default:
		res, err = c.callOpenAI(ctx, cfg, req, onEvent)
	}
	durMs := time.Since(t0).Milliseconds()
	meta := map[string]any{
		"proto":    cfg.Proto,
		"endpoint": endpoint,
		"model":    req.Model,
		"status":   res.StatusCode,
		"ms":       durMs,
		"effort":   req.Effort,
	}
	if err != nil {
		if ctx.Err() != nil && strings.Contains(err.Error(), "context canceled") {
			c.Logger.Info("http", fmt.Sprintf("请求已取消/早停 %s (%dms)", req.Model, durMs), meta)
		} else {
			meta["error"] = err.Error()
			c.Logger.Error("http", fmt.Sprintf("请求失败 %s: %v", req.Model, err), meta)
		}
	} else {
		c.Logger.Info("http", fmt.Sprintf("HTTP %d %s (%dms)", res.StatusCode, req.Model, durMs), meta)
	}
	return res, err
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
	ctx := ""
	if resp.Request != nil && resp.Request.URL != nil {
		ctx = fmt.Sprintf(" (%s %s)", resp.Request.Method, resp.Request.URL.String())
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil || len(b) == 0 {
		return fmt.Sprintf("HTTP %d%s", resp.StatusCode, ctx)
	}
	msg := strings.TrimSpace(string(b))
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
		if ev.Usage.InputTokens > 0 {
			res.Usage.InputTokens = ev.Usage.InputTokens
		}
		if ev.Usage.OutputTokens > 0 {
			res.Usage.OutputTokens = ev.Usage.OutputTokens
		}
		if ev.Usage.ReasoningTokens > 0 {
			res.Usage.ReasoningTokens = ev.Usage.ReasoningTokens
		}
		if ev.Usage.TotalTokens > 0 {
			res.Usage.TotalTokens = ev.Usage.TotalTokens
		}
	}
	if onEvent != nil {
		onEvent(ev)
	}
}
