package scheduler

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"modellens/internal/logger"
	"modellens/internal/store"
)

type notification struct {
	Event         string               `json:"event"`
	ScheduleID    string               `json:"scheduleId"`
	ScheduleName  string               `json:"scheduleName"`
	Target        store.ScheduleTarget `json:"target"`
	Reason        string               `json:"reason"`
	Summary       string               `json:"summary"`
	TTFTSec       float64              `json:"ttftSec"`
	TPS           float64              `json:"tps"`
	MatchedModel  string               `json:"matchedModel"`
	ExpectedModel string               `json:"expectedModel"`
	RecordID      string               `json:"recordId"`
	Time          string               `json:"time"`
}

func validateDestination(config store.AlertConfig) error {
	switch config.Channel {
	case "telegram":
		if strings.TrimSpace(config.BotToken) == "" || strings.ContainsAny(config.BotToken, " /?#\r\n") || strings.TrimSpace(config.ChatID) == "" {
			return errors.New("请填写 Telegram Bot Token 和 Chat ID")
		}
	case "webhook", "bark", "feishu":
		endpoint, err := url.Parse(config.URL)
		if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
			return errors.New("请填写有效的 HTTP 或 HTTPS 推送地址")
		}
	default:
		return errors.New("请选择告警渠道")
	}
	return nil
}

func sendAlert(ctx context.Context, client *http.Client, config store.AlertConfig, notice notification) error {
	if err := validateDestination(config); err != nil {
		return err
	}
	endpoint := config.URL
	title := "ModelLens · " + notice.ScheduleName
	body := notice.Reason + "\n" + notice.Summary
	if notice.Target.Model != "" {
		body = fmt.Sprintf("%s · %s\n%s", notice.Target.ChannelName, notice.Target.Model, body)
	}
	var payload any = notice
	switch config.Channel {
	case "telegram":
		endpoint = "https://api.telegram.org/bot" + config.BotToken + "/sendMessage"
		payload = map[string]string{"chat_id": config.ChatID, "text": title + "\n" + body}
	case "feishu":
		message := map[string]any{"msg_type": "text", "content": map[string]string{"text": title + "\n" + body}}
		if config.Secret != "" {
			stamp := strconv.FormatInt(time.Now().Unix(), 10)
			mac := hmac.New(sha256.New, []byte(stamp+"\n"+config.Secret))
			message["timestamp"], message["sign"] = stamp, base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		payload = message
	case "bark":
		payload = map[string]string{"title": title, "body": body}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return errors.New("告警数据编码失败")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return errors.New("告警地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	sender := *client
	sender.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := sender.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errors.New("告警请求超时")
		}
		return errors.New("告警请求失败，请检查地址及代理设置")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("告警服务返回 HTTP %d", resp.StatusCode)
	}
	if config.Channel == "webhook" {
		return nil
	}
	var reply struct {
		OK     bool `json:"ok"`
		Code   *int `json:"code"`
		Status *int `json:"StatusCode"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&reply) != nil {
		return errors.New("告警服务响应无效")
	}
	switch config.Channel {
	case "telegram":
		if reply.OK {
			return nil
		}
	case "feishu":
		if (reply.Code != nil && *reply.Code == 0) || (reply.Code == nil && reply.Status != nil && *reply.Status == 0) {
			return nil
		}
	case "bark":
		if reply.Code != nil && *reply.Code == 200 {
			return nil
		}
	}
	return errors.New("告警服务拒绝推送，请检查渠道配置")
}

func (scheduler *Scheduler) TestAlert(ctx context.Context, config store.AlertConfig, name string) error {
	if name == "" {
		name = "巡检计划"
	}
	return sendAlert(ctx, scheduler.runner.HTTPClient(), config, notification{Event: "test", ScheduleName: name, Reason: "测试告警", Summary: "已连接巡检通知渠道。", Time: time.Now().Format(time.RFC3339)})
}

func alertReason(config store.AlertConfig, run *store.ScheduleRun, previous store.ScheduleRun) string {
	run.Baseline = run.ExpectedModel
	if run.Baseline == "" {
		run.Baseline = previous.Baseline
	}
	if run.FPMatchModel != "" && run.FPStatus != "warn" && run.FPStatus != "skipped" {
		if run.Baseline == "" {
			run.Baseline = run.FPMatchModel
		}
		run.Drift = !strings.EqualFold(run.Baseline, run.FPMatchModel)
	}
	if !config.Enabled {
		return ""
	}
	var reasons []string
	if config.OnDrift && run.Drift {
		reasons = append(reasons, "模型漂移："+run.Baseline+" → "+run.FPMatchModel)
	}
	if config.OnError && (run.Status == "error" || run.Status == "bad") {
		reasons = append(reasons, "检测失败或结果异常")
	}
	if config.OnBadHealth && run.HealthBad > 0 {
		reasons = append(reasons, "基础体检异常")
	}
	if len(reasons) == 0 {
		return ""
	}
	run.Failures = previous.Failures + 1
	if run.Failures < config.ConsecutiveFailures {
		return ""
	}
	return strings.Join(reasons, "；")
}

func (scheduler *Scheduler) notify(ctx context.Context, plan store.Schedule, target store.ScheduleTarget, run *store.ScheduleRun, summary string) {
	previous, err := scheduler.store.LastTargetRun(plan.ID, target)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		run.AlertError = "无法读取上次检测结果"
		return
	}
	reason := alertReason(plan.AlertConfig, run, previous)
	if reason == "" || ctx.Err() != nil {
		return
	}
	notice := notification{Event: "alert", ScheduleID: plan.ID, ScheduleName: plan.Name, Target: target, Reason: reason, Summary: summary, TTFTSec: run.TTFTText, TPS: run.TPS, MatchedModel: run.FPMatchModel, ExpectedModel: target.ExpectedModel, RecordID: run.RecordID, Time: run.CreatedAt}
	config := plan.AlertConfig
	if err := sendAlert(ctx, scheduler.runner.HTTPClient(), config, notice); err != nil {
		run.AlertError = logger.Redact(err.Error(), config.Secret, config.BotToken, config.URL)
	} else {
		run.AlertSent = true
	}
}
