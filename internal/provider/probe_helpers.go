package provider

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

// FetchModels retrieves available model IDs from the channel's /models endpoint.
func (c *Client) FetchModels(ctx context.Context, cfg ChannelConfig) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	endpoint := ResolveModelsEndpoint(cfg.BaseURL, cfg.ModelsPath)
	reqCfg := cfg
	httpReq, err := c.newRequest(ctx, "GET", endpoint, nil, reqCfg)
	if err != nil {
		return nil, err
	}
	// Many Anthropic-compatible relays still expect Authorization Bearer on /models
	if cfg.Proto == ProtoAnthropic && cfg.APIKey != "" {
		httpReq.Header.Set("x-api-key", cfg.APIKey)
		httpReq.Header.Set("anthropic-version", "2023-06-01")
	}

	resp, err := c.HTTP.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New(readErrorBody(resp))
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	out := make([]string, 0, len(parsed.Data)+len(parsed.Models))
	for _, m := range parsed.Data {
		id := strings.TrimSpace(m.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, m := range parsed.Models {
		id := strings.TrimSpace(m.ID)
		if id == "" {
			id = strings.TrimPrefix(strings.TrimSpace(m.Name), "models/")
		}
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

// DetectProtocols concurrently probes openai, responses, and anthropic endpoints.
func (c *Client) DetectProtocols(ctx context.Context, cfg ChannelConfig, trialModel string) []ProtocolProbeResult {
	protos := []string{ProtoOpenAI, ProtoResponses, ProtoAnthropic}
	results := make([]ProtocolProbeResult, len(protos))

	if strings.TrimSpace(trialModel) == "" {
		if models, err := c.FetchModels(ctx, cfg); err == nil && len(models) > 0 {
			trialModel = models[0]
		} else {
			trialModel = "gpt-4o-mini"
		}
	}

	var wg sync.WaitGroup
	for i, p := range protos {
		wg.Add(1)
		go func(idx int, proto string) {
			defer wg.Done()
			pCfg := cfg
			pCfg.Proto = proto
			pCfg.TimeoutSec = 15
			pCfg.ChatPath = ""
			ep := ResolveChatEndpoint(pCfg.BaseURL, proto, "")
			start := time.Now()
			res, err := c.StreamChat(ctx, pCfg, ChatRequest{
				Model:     trialModel,
				Prompt:    "ping",
				Effort:    "off",
				MaxTokens: 8,
				Stream:    false,
			}, nil)
			lat := time.Since(start).Milliseconds()
			pr := ProtocolProbeResult{
				Proto:      proto,
				StatusCode: res.StatusCode,
				LatencyMs:  lat,
				Endpoint:   ep,
			}
			if err == nil {
				pr.OK = true
			} else {
				pr.Error = err.Error()
			}
			results[idx] = pr
		}(i, p)
	}
	wg.Wait()
	return results
}

// TestModels sends a tiny direct request to each model ID and records reachability & latency.
func (c *Client) TestModels(ctx context.Context, cfg ChannelConfig, models []string) []ModelTestResult {
	results := make([]ModelTestResult, len(models))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)

	for i, model := range models {
		wg.Add(1)
		go func(idx int, m string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			tCfg := cfg
			if tCfg.TimeoutSec <= 0 || tCfg.TimeoutSec > 20 {
				tCfg.TimeoutSec = 20
			}
			start := time.Now()
			res, err := c.StreamChat(ctx, tCfg, ChatRequest{
				Model:     strings.TrimSpace(m),
				Prompt:    "Reply OK",
				Effort:    "off",
				MaxTokens: 8,
				Stream:    false,
			}, nil)
			lat := time.Since(start).Milliseconds()
			mt := ModelTestResult{
				Model:         m,
				LatencyMs:     lat,
				ReturnedModel: res.ReturnedModel,
			}
			if err == nil {
				mt.OK = true
			} else {
				mt.Error = err.Error()
			}
			results[idx] = mt
		}(i, model)
	}
	wg.Wait()
	return results
}
