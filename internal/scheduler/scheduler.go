package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/runner"
	"modellens/internal/store"
)

var ErrBusy = errors.New("该计划正在采样")
var ErrLimit = errors.New("已达到计划次数上限")

type Scheduler struct {
	store   *store.Store
	runner  *runner.Runner
	mu      sync.Mutex
	running map[string]context.CancelFunc
	workers sync.WaitGroup
	stopped bool
}

func New(st *store.Store, audits *runner.Runner) *Scheduler {
	return &Scheduler{store: st, runner: audits, running: make(map[string]context.CancelFunc)}
}

func (scheduler *Scheduler) Save(id string, input store.Schedule) (store.Schedule, error) {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	now := time.Now().UTC()
	plan := store.Schedule{ID: fmt.Sprintf("sch_%d", now.UnixNano()), CreatedAt: now.Format(time.RFC3339)}
	if id != "" {
		if scheduler.running[id] != nil {
			return plan, ErrBusy
		}
		previous, err := scheduler.store.GetSchedule(id)
		if err != nil {
			return plan, err
		}
		plan = previous
	}
	input.ResolveTargets()
	plan.Name, plan.Effort = strings.TrimSpace(input.Name), input.Effort
	if plan.Name == "" || len(input.Targets) == 0 {
		return plan, errors.New("请填写计划名称和模型")
	}
	if input.MaxRuns < 0 || input.FPRounds < 0 || input.FPRounds > 3 {
		return plan, errors.New("采样间隔、次数或指纹轮数无效")
	}
	plan.Targets = slices.Clone(input.Targets)
	for index := range plan.Targets {
		target := &plan.Targets[index]
		target.Model = strings.TrimSpace(target.Model)
		target.ExpectedModel = strings.TrimSpace(target.ExpectedModel)
		if target.Model == "" {
			return plan, errors.New("请选择模型")
		}
		if target.ExpectedModel == "" && target.Model == probe.AstraModel {
			target.ExpectedModel = probe.AstraModel
		}
		channel, err := scheduler.store.GetChannel(target.ChannelID)
		if err != nil {
			return plan, err
		}
		if channel == nil {
			return plan, errors.New("未找到中转站")
		}
		target.ChannelName = channel.Name
		if slices.Contains(plan.Targets[:index], *target) {
			return plan, errors.New("巡检目标重复")
		}
		if index == 0 {
			plan.ChannelID, plan.ChannelName, plan.Brand, plan.Model = channel.ID, channel.Name, channel.Brand, target.Model
		}
	}
	if plan.Effort == "" {
		plan.Effort = "low"
	}
	if !slices.Contains([]string{"default", "off", "low", "medium", "high", "xhigh"}, plan.Effort) {
		return plan, errors.New("思考强度无效")
	}
	for index, key := range input.AdvancedTests {
		if probe.AdvancedName(key) == "" || slices.Contains(input.AdvancedTests[:index], key) {
			return plan, errors.New("高级专项无效或重复")
		}
	}
	if input.ContextLength == "" {
		input.ContextLength = probe.DefaultContextLen
	}
	if probe.ContextTokens(input.ContextLength) == 0 {
		return plan, errors.New("上下文长度无效")
	}
	plan.FPForceLow, plan.Tokenizer, plan.CheckTools = input.FPForceLow, input.Tokenizer, input.CheckTools
	plan.AdvancedTests, plan.ContextLength = input.AdvancedTests, input.ContextLength
	plan.AlertConfig = input.AlertConfig
	if plan.AlertConfig.ConsecutiveFailures < 0 {
		return plan, errors.New("连续失败阈值无效")
	}
	if plan.AlertConfig.ConsecutiveFailures == 0 {
		plan.AlertConfig.ConsecutiveFailures = 1
	}
	if plan.AlertConfig.Enabled {
		if !plan.AlertConfig.OnError && !plan.AlertConfig.OnDrift && !plan.AlertConfig.OnBadHealth {
			return plan, errors.New("请至少选择一个告警条件")
		}
		if err := validateDestination(plan.AlertConfig); err != nil {
			return plan, err
		}
	}
	plan.ScheduleMode, plan.DailyTimes, plan.CronExpr = input.ScheduleMode, input.DailyTimes, strings.TrimSpace(input.CronExpr)
	if plan.ScheduleMode == "" {
		plan.ScheduleMode = Interval
	}
	plan.IntervalMinutes, plan.MaxRuns, plan.FPRounds = input.IntervalMinutes, input.MaxRuns, input.FPRounds
	if plan.ScheduleMode != Interval {
		plan.MaxRuns = 0
	}
	plan.CheckHealth, plan.Enabled = input.CheckHealth, input.Enabled
	if err := reschedule(&plan, now); err != nil {
		return plan, err
	}
	return plan, scheduler.store.SaveSchedule(plan)
}

func (scheduler *Scheduler) Toggle(id string) (store.Schedule, error) {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	plan, err := scheduler.store.GetSchedule(id)
	if err != nil {
		return plan, err
	}
	if !plan.Enabled && plan.Exhausted() {
		return plan, ErrLimit
	}
	plan.Enabled = !plan.Enabled
	if err := reschedule(&plan, time.Now().UTC()); err != nil {
		return plan, err
	}
	return plan, scheduler.store.SaveSchedule(plan)
}

func (scheduler *Scheduler) Delete(id string) error {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.running[id] != nil {
		return ErrBusy
	}
	return scheduler.store.DeleteSchedule(id)
}

func (scheduler *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	scheduler.mu.Lock()
	scheduler.stopped = false
	scheduler.mu.Unlock()
	if ctx.Err() == nil {
		scheduler.tick()
	}
	for {
		select {
		case <-ctx.Done():
			scheduler.mu.Lock()
			scheduler.stopped = true
			for _, cancel := range scheduler.running {
				cancel()
			}
			scheduler.mu.Unlock()
			scheduler.workers.Wait()
			return
		case <-ticker.C:
			scheduler.tick()
		}
	}
}

func due(plan store.Schedule, now time.Time) bool {
	next, err := time.Parse(time.RFC3339, plan.NextRunAt)
	return plan.Enabled && !plan.Exhausted() && err == nil && !next.After(now)
}

func interrupted(plan store.Schedule) bool {
	return plan.LastStatus == "running" || (plan.LastStatus == "error" && plan.LastSummary == "上次采样中断")
}

func (scheduler *Scheduler) tick() {
	plans, err := scheduler.store.ListSchedules()
	if err != nil {
		log.Printf("list schedules: %v", err)
		return
	}
	for _, plan := range plans {
		if due(plan, time.Now()) || interrupted(plan) {
			if err := scheduler.start(plan.ID, false); err != nil && !errors.Is(err, ErrBusy) && !errors.Is(err, sql.ErrNoRows) {
				log.Printf("schedule %s: %v", plan.ID, err)
			}
		}
	}
}

func (scheduler *Scheduler) RunNow(id string) error { return scheduler.start(id, true) }

func (scheduler *Scheduler) start(id string, manual bool) error {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	if scheduler.stopped {
		return context.Canceled
	}
	if scheduler.running[id] != nil {
		return ErrBusy
	}
	plan, err := scheduler.store.GetSchedule(id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if interrupted(plan) {
		var results []store.ScheduleRun
		for _, target := range plan.Targets {
			result := store.ScheduleRun{Status: "error", Error: "上次采样中断，未收到检测结果。", CreatedAt: plan.LastRunAt}
			setTarget(&result, target)
			results = append(results, result)
		}
		plan, err = scheduler.store.CompleteScheduleRuns(id, results, "上次采样中断，请查看记录", now, plan.NextRunAt)
		if err != nil {
			return err
		}
	}
	if !manual && !due(plan, now) {
		return nil
	}
	if plan.Exhausted() {
		return ErrLimit
	}
	plan.LastStatus, plan.LastSummary = "running", "正在采样"
	plan.LastRunAt = now.Format(time.RFC3339)
	if err := reschedule(&plan, now); err != nil {
		return err
	}
	if err := scheduler.store.SaveSchedule(plan); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	scheduler.running[id] = cancel
	scheduler.workers.Go(func() {
		defer cancel()
		scheduler.sample(ctx, plan)
	})
	return nil
}

func auditRequest(plan store.Schedule, target store.ScheduleTarget) runner.AuditRequest {
	request := runner.AuditRequest{ScheduleID: plan.ID, ChannelID: target.ChannelID, Model: target.Model, ExpectedModel: target.ExpectedModel,
		Effort: plan.Effort, SpeedRounds: 1, FPRounds: plan.FPRounds, FPForceLow: plan.FPForceLow, Tokenizer: plan.Tokenizer,
		CheckHealth: &plan.CheckHealth, CheckTools: plan.CheckTools, ContextLength: plan.ContextLength, PelicanMode: "off"}
	for _, key := range plan.AdvancedTests {
		if probe.AdvancedAllowed(key, target.ExpectedModel) {
			request.AdvancedTests = append(request.AdvancedTests, key)
		}
	}
	return request
}

func (scheduler *Scheduler) audit(ctx context.Context, req runner.AuditRequest) (store.Record, error) {
	if err := ctx.Err(); err != nil {
		return store.Record{}, err
	}
	id, err := scheduler.runner.Start(req)
	if err != nil {
		return store.Record{}, err
	}
	stop := context.AfterFunc(ctx, func() { scheduler.runner.Cancel(id) })
	defer stop()
	events, backlog, done, found := scheduler.runner.Subscribe(id)
	if !found {
		return store.Record{}, errors.New("未找到采样任务")
	}
	if !done {
		defer scheduler.runner.Unsubscribe(id, events)
		for event := range events {
			backlog = append(backlog, event)
		}
	}
	for _, event := range backlog {
		switch event.Type {
		case "completed":
			return event.Payload.(store.Record), nil
		case "error":
			return store.Record{}, fmt.Errorf("%v", event.Payload.(map[string]any)["error"])
		case "cancelled":
			return store.Record{}, context.Canceled
		}
	}
	return store.Record{}, errors.New("采样已取消")
}

func summarize(record store.Record, err error, fpRequested bool) (store.ScheduleRun, string) {
	result := store.ScheduleRun{Status: "ok", RecordID: record.ID, TTFTText: record.TTFTText, TPS: record.TPS, FPStatus: record.FPStatus, FPMatchModel: record.FPMatchModel, FPConfidence: record.FPConfidence}
	if err != nil {
		result.Status, result.Error = "error", logger.Redact(err.Error())
		if errors.Is(err, context.Canceled) {
			result.Error = "采样中断：检测任务已取消。"
			return result, "采样已取消，请查看记录"
		}
		return result, "采样失败，请查看记录"
	}
	for _, check := range record.HealthChecks {
		switch check.Status {
		case "ok":
			result.HealthOK++
		case "warn":
			result.HealthWarn++
		case "bad":
			result.HealthBad++
		}
	}
	var advanced []string
	for _, item := range record.AdvancedTests {
		score := fmt.Sprintf("%.0f%%", item.ScorePct)
		if item.Status == "skipped" {
			score = "跳过"
		} else if item.ScorePct < 0 {
			score = "失败"
		}
		advanced = append(advanced, item.Name+" "+score)
		if item.Status == "bad" || item.Status == "error" {
			result.Status = "bad"
		} else if item.Status == "warn" && result.Status == "ok" {
			result.Status = "warn"
		}
	}
	result.AdvancedSummary = strings.Join(advanced, " · ")
	if result.HealthBad > 0 || record.FPStatus == "bad" || (fpRequested && record.FPStatus == "skipped") {
		result.Status = "bad"
	} else if result.Status == "ok" && (result.HealthWarn > 0 || record.FPStatus == "warn" || (fpRequested && record.FPStatus != "ok")) {
		result.Status = "warn"
	}
	return result, fmt.Sprintf("首字 %.2f 秒，每秒 %.1f 个词元", record.TTFTText, record.TPS)
}

func setTarget(run *store.ScheduleRun, target store.ScheduleTarget) {
	run.TargetChannelID, run.TargetChannelName = target.ChannelID, target.ChannelName
	run.TargetModel, run.ExpectedModel = target.Model, target.ExpectedModel
}

func (scheduler *Scheduler) sample(ctx context.Context, plan store.Schedule) {
	var results []store.ScheduleRun
	var summary string
	normal := 0
	for _, target := range plan.Targets {
		record, err := scheduler.audit(ctx, auditRequest(plan, target))
		result, text := summarize(record, err, plan.FPRounds > 0)
		setTarget(&result, target)
		result.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		scheduler.notify(ctx, plan, target, &result, text)
		if result.Drift && result.Status == "ok" {
			result.Status = "warn"
		}
		if result.Status == "ok" {
			normal++
		}
		results = append(results, result)
		summary = text
	}
	if len(results) > 1 {
		summary = fmt.Sprintf("%d / %d 个目标正常", normal, len(results))
	}
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	defer delete(scheduler.running, plan.ID)
	now := time.Now().UTC()
	err := reschedule(&plan, now)
	if err == nil {
		_, err = scheduler.store.CompleteScheduleRuns(plan.ID, results, summary, now, plan.NextRunAt)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.Printf("save schedule %s: %v", plan.ID, err)
	}
}
