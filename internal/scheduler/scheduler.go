package scheduler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
	"modellens/internal/runner"
	"modellens/internal/store"
)

var ErrBusy = errors.New("该计划正在采样")
var ErrLimit = errors.New("已达到计划次数上限")

type Scheduler struct {
	store   *store.Store
	runner  *runner.Runner
	mu      sync.Mutex
	running map[string]bool
}

func New(st *store.Store, audits *runner.Runner) *Scheduler {
	return &Scheduler{store: st, runner: audits, running: make(map[string]bool)}
}

func exhausted(plan store.Schedule) bool {
	return plan.MaxRuns > 0 && plan.CompletedRuns >= plan.MaxRuns
}

func reschedule(plan *store.Schedule, now time.Time) {
	plan.UpdatedAt = now.Format(time.RFC3339)
	plan.NextRunAt = ""
	if exhausted(*plan) {
		plan.Enabled = false
	}
	if plan.Enabled {
		plan.NextRunAt = now.Add(time.Duration(plan.IntervalMinutes) * time.Minute).Format(time.RFC3339)
	}
}

func (scheduler *Scheduler) Save(id string, input store.Schedule) (store.Schedule, error) {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	now := time.Now().UTC()
	plan := store.Schedule{ID: fmt.Sprintf("sch_%d", now.UnixNano()), CreatedAt: now.Format(time.RFC3339)}
	if id != "" {
		previous, err := scheduler.store.GetSchedule(id)
		if err != nil {
			return plan, err
		}
		plan = previous
	}
	plan.Name, plan.Model, plan.Effort = strings.TrimSpace(input.Name), strings.TrimSpace(input.Model), input.Effort
	if plan.Name == "" || plan.Model == "" {
		return plan, errors.New("请填写计划名称和模型")
	}
	if input.IntervalMinutes < 5 || input.IntervalMinutes > 1440 || input.MaxRuns < 0 || input.FPRounds < 0 || input.FPRounds > 3 {
		return plan, errors.New("采样间隔、次数或指纹轮数无效")
	}
	channel, err := scheduler.store.GetChannel(input.ChannelID)
	if err != nil {
		return plan, err
	}
	if channel == nil {
		return plan, errors.New("未找到渠道")
	}
	if plan.Effort == "" {
		plan.Effort = "low"
	}
	plan.ChannelID, plan.ChannelName, plan.Brand = channel.ID, channel.Name, channel.Brand
	plan.IntervalMinutes, plan.MaxRuns, plan.FPRounds = input.IntervalMinutes, input.MaxRuns, input.FPRounds
	plan.CheckHealth, plan.Enabled = input.CheckHealth, input.Enabled
	reschedule(&plan, now)
	return plan, scheduler.store.SaveSchedule(plan, nil)
}

func (scheduler *Scheduler) Toggle(id string) (store.Schedule, error) {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	plan, err := scheduler.store.GetSchedule(id)
	if err != nil {
		return plan, err
	}
	if !plan.Enabled && exhausted(plan) {
		return plan, ErrLimit
	}
	plan.Enabled = !plan.Enabled
	reschedule(&plan, time.Now().UTC())
	return plan, scheduler.store.SaveSchedule(plan, nil)
}

func (scheduler *Scheduler) Delete(id string) error {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	return scheduler.store.DeleteSchedule(id)
}

func (scheduler *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	scheduler.tick()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			scheduler.tick()
		}
	}
}

func due(plan store.Schedule, now time.Time) bool {
	next, err := time.Parse(time.RFC3339, plan.NextRunAt)
	return plan.Enabled && !exhausted(plan) && err == nil && !next.After(now)
}

func (scheduler *Scheduler) tick() {
	plans, err := scheduler.store.ListSchedules()
	if err != nil {
		log.Printf("list schedules: %v", err)
		return
	}
	for _, plan := range plans {
		if due(plan, time.Now()) || plan.LastStatus == "running" {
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
	if scheduler.running[id] {
		return ErrBusy
	}
	plan, err := scheduler.store.GetSchedule(id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if !manual && !due(plan, now) {
		if plan.LastStatus == "running" {
			plan.LastStatus, plan.LastSummary = "error", "上次采样中断"
			return scheduler.store.SaveSchedule(plan, nil)
		}
		return nil
	}
	if exhausted(plan) {
		return ErrLimit
	}
	plan.LastStatus, plan.LastSummary = "running", "正在采样"
	plan.LastRunAt = now.Format(time.RFC3339)
	reschedule(&plan, now)
	if err := scheduler.store.SaveSchedule(plan, nil); err != nil {
		return err
	}
	scheduler.running[id] = true
	go scheduler.sample(plan)
	return nil
}

func (scheduler *Scheduler) audit(plan store.Schedule) (store.Record, error) {
	id, err := scheduler.runner.Start(runner.AuditRequest{ChannelID: plan.ChannelID, Model: plan.Model, Effort: plan.Effort, SpeedRounds: 1, FPRounds: plan.FPRounds, CheckHealth: &plan.CheckHealth, PelicanMode: "off"})
	if err != nil {
		return store.Record{}, err
	}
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
		}
	}
	return store.Record{}, errors.New("采样已取消")
}

func summarize(record store.Record, err error, fpRequested bool) (store.ScheduleRun, string) {
	result := store.ScheduleRun{Status: "ok", RecordID: record.ID, TTFTText: record.TTFTText, TPS: record.TPS, FPStatus: record.FPStatus, FPMatchModel: record.FPMatchModel, FPConfidence: record.FPConfidence}
	if err != nil {
		result.Status, result.Error = "error", logger.Redact(err.Error())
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
	if result.HealthBad > 0 || record.FPStatus == "bad" {
		result.Status = "bad"
	} else if result.HealthWarn > 0 || record.FPStatus == "warn" || (fpRequested && record.FPStatus != "ok") {
		result.Status = "warn"
	}
	return result, fmt.Sprintf("首字 %.2f 秒，每秒 %.1f 个词元", record.TTFTText, record.TPS)
}

func (scheduler *Scheduler) sample(plan store.Schedule) {
	record, err := scheduler.audit(plan)
	result, summary := summarize(record, err, plan.FPRounds > 0)
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	defer delete(scheduler.running, plan.ID)
	latest, err := scheduler.store.GetSchedule(plan.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err == nil {
		now := time.Now().UTC()
		result.ID, result.ScheduleID, result.CreatedAt = fmt.Sprintf("sample_%d", now.UnixNano()), plan.ID, now.Format(time.RFC3339Nano)
		latest.CompletedRuns++
		latest.LastStatus, latest.LastSummary = result.Status, summary
		reschedule(&latest, now)
		err = scheduler.store.SaveSchedule(latest, &result)
	}
	if err != nil {
		log.Printf("save schedule %s: %v", plan.ID, err)
	}
}
