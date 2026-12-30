package runner

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/store"
)

type AdvancedRequest struct {
	ChannelID  string   `json:"channelId"`
	Model      string   `json:"model"`
	Effort     string   `json:"effort"`
	Tests      []string `json:"tests"`
	ContextLen string   `json:"contextLen"`
}

func (rn *Runner) StartAdvanced(req AdvancedRequest) (string, error) {
	if len(req.Tests) == 0 || len(req.Tests) > 4 || strings.TrimSpace(req.Model) == "" {
		return "", fmt.Errorf("请选择模型和检测项")
	}
	for index, key := range req.Tests {
		if !probe.AdvancedAllowed(key, "") || slices.Contains(req.Tests[:index], key) {
			return "", fmt.Errorf("检测项无效或重复：%s", key)
		}
	}
	if req.ContextLen == "" {
		req.ContextLen = probe.DefaultContextLen
	}
	if probe.ContextTokens(req.ContextLen) == 0 {
		return "", fmt.Errorf("上下文长度无效")
	}
	if req.Effort == "" {
		req.Effort = "low"
	}
	channel, err := rn.store.GetChannel(req.ChannelID)
	if err != nil {
		return "", err
	}
	if channel == nil {
		return "", fmt.Errorf("未找到渠道")
	}
	now := time.Now().UTC()
	run := store.AdvancedRun{ID: fmt.Sprintf("adv_%d", now.UnixNano()), ChannelID: channel.ID, ChannelName: channel.Name, Brand: channel.Brand, Proto: channel.Proto, Model: req.Model, Effort: req.Effort, ContextLen: req.ContextLen, SelectedTests: slices.Clone(req.Tests), CreatedAt: now.Format(time.RFC3339Nano)}
	ctx, cancel := context.WithCancel(context.Background())
	active := &activeRun{id: run.ID, cancel: cancel}
	rn.mu.Lock()
	rn.runs[run.ID] = active
	rn.mu.Unlock()
	go rn.executeAdvanced(ctx, active, channelConfig(*channel), run)
	return run.ID, nil
}

func (rn *Runner) executeAdvanced(ctx context.Context, active *activeRun, cfg provider.ChannelConfig, run store.AdvancedRun) {
	defer rn.expireAfter(active, runRetention)
	defer active.cancel()
	active.emit("adv_stage", map[string]string{"stage": "started", "message": "正在准备检测"})
	for _, key := range run.SelectedTests {
		if ctx.Err() != nil {
			break
		}
		active.emit("adv_item_start", map[string]string{"key": key, "name": probe.AdvancedName(key)})
		var item store.AdvancedTestItem
		switch key {
		case "tokenizer":
			item = probe.RunTokenizerFingerprintWithProgress(ctx, rn.client, cfg, run.Model, func(done, total int, label string) {
				active.emit("adv_stage", map[string]string{
					"stage":   key,
					"message": fmt.Sprintf("%s · 已完成 %d/%d 组特征文本…", probe.AdvancedName(key), done, total),
					"label":   label,
				})
			})
		case "multi_needle":
			item = probe.RunMultiNeedle(ctx, rn.client, cfg, run.Model, run.Effort, run.ContextLen)
		case "ifbench":
			item = probe.RunIFBench(ctx, rn.client, cfg, run.Model, run.Effort)
		case "multi_if":
			item = probe.RunMultiIF(ctx, rn.client, cfg, run.Model, run.Effort)
		}
		if ctx.Err() != nil {
			break
		}
		run.Items = append(run.Items, item)
		run.TotalInputTokens += item.InputTokens
		run.TotalOutputTokens += item.OutputTokens
		active.emit("adv_item_done", item)
	}
	if ctx.Err() != nil {
		active.emit("cancelled", map[string]string{"message": "已取消本次检测"})
		return
	}
	active.emit("adv_stage", map[string]string{"stage": "saving", "message": "正在保存结果"})
	if err := rn.store.SaveAdvancedRun(run); err != nil {
		active.emit("error", map[string]string{"error": err.Error()})
		return
	}
	active.emit("adv_completed", run)
}
