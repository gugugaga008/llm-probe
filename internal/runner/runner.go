package runner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/store"
)

type AuditRequest struct {
	ScheduleID      string   `json:"-"`
	ChannelID       string   `json:"channelId"`
	Model           string   `json:"model"`
	ExpectedModel   string   `json:"expectedModel"`
	Effort          string   `json:"effort"`
	SpeedRounds     int      `json:"speedRounds"`
	FPRounds        int      `json:"fpRounds"`
	FPForceLow      bool     `json:"fpForceLow"`
	Tokenizer       bool     `json:"tokenizer"`
	CheckHealth     *bool    `json:"checkHealth"`
	CheckTools      bool     `json:"checkTools"`
	PelicanMode     string   `json:"pelicanMode"`
	DrawPromptMode  string   `json:"drawPromptMode"`
	DrawPromptTitle string   `json:"drawPromptTitle"`
	AdvancedTests   []string `json:"advancedTests,omitempty"`
	ContextLength   string   `json:"contextLength,omitempty"`
}

type Event struct {
	Type    string `json:"type"`
	RunID   string `json:"runId"`
	Payload any    `json:"payload"`
}

type activeRun struct {
	id     string
	cancel context.CancelFunc
	mu     sync.Mutex
	subs   []chan Event
	events []Event
	done   bool
}

const (
	runRetention   = 5 * time.Minute
	lifecycleSlots = 1 + 2 + 1
)

func (run *activeRun) clearProgress(kind string) {
	run.events = slices.DeleteFunc(run.events, func(event Event) bool {
		progress, ok := event.Payload.(probe.PelicanProgress)
		return event.Type == "pelican_progress" && ok && progress.Kind == kind
	})
}

func (run *activeRun) emit(eventType string, payload any) {
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.done {
		return
	}
	terminal := eventType == "completed" || eventType == "adv_completed" || eventType == "error" || eventType == "cancelled"
	lifecycle := terminal || eventType == "core_ready" || eventType == "pelican_update"
	if eventType == "pelican_progress" {
		run.clearProgress(payload.(probe.PelicanProgress).Kind)
	}
	event := Event{Type: eventType, RunID: run.id, Payload: payload}
	run.events = append(run.events, event)
	for _, subscriber := range run.subs {
		if eventType == "pelican_progress" && len(subscriber) > 0 {
			continue
		}
		if lifecycle || len(subscriber) < cap(subscriber)-lifecycleSlots {
			subscriber <- event
		}
	}
	if terminal {
		run.done = true
		for _, subscriber := range run.subs {
			close(subscriber)
		}
		run.subs = nil
	}
}

func (run *activeRun) stage(stage, message string) {
	run.emit("stage", map[string]any{"stage": stage, "message": message})
}

func (run *activeRun) subscribe() (<-chan Event, []Event, bool) {
	run.mu.Lock()
	defer run.mu.Unlock()
	backlog := make([]Event, len(run.events))
	copy(backlog, run.events)
	if run.done {
		return nil, backlog, true
	}
	channel := make(chan Event, 64)
	run.subs = append(run.subs, channel)
	return channel, backlog, false
}

type Runner struct {
	store  *store.Store
	client *provider.Client
	fpMgr  *probe.FingerprintManager
	logger *logger.Logger
	mu     sync.Mutex
	runs   map[string]*activeRun
	drawMu sync.Mutex
	draws  map[drawKey]*drawAttempt
}

func New(st *store.Store, client *provider.Client, fpMgr *probe.FingerprintManager, lg *logger.Logger) *Runner {
	return &Runner{store: st, client: client, fpMgr: fpMgr, logger: lg, runs: map[string]*activeRun{}, draws: make(map[drawKey]*drawAttempt)}
}

func (rn *Runner) HTTPClient() *http.Client { return rn.client.HTTP }

func (rn *Runner) Start(req AuditRequest) (string, error) {
	ch, err := rn.store.GetChannel(req.ChannelID)
	if err != nil {
		return "", err
	}
	if ch == nil {
		return "", fmt.Errorf("channel not found: %s", req.ChannelID)
	}
	if req.Model == "" {
		if len(ch.Models) == 0 {
			return "", fmt.Errorf("no model selected")
		}
		req.Model = ch.Models[0]
	}
	if req.Effort == "" {
		req.Effort = "high"
	}
	if req.SpeedRounds <= 0 && len(req.AdvancedTests) == 0 {
		req.SpeedRounds = 1
	}
	req.FPRounds = max(0, min(req.FPRounds, 3))
	if req.PelicanMode == "" {
		req.PelicanMode = "both"
	}
	if req.DrawPromptMode != probe.DrawModePelican {
		req.DrawPromptMode = probe.DrawModeRandom
	}
	req.AdvancedTests = slices.Clone(req.AdvancedTests)
	for index, key := range req.AdvancedTests {
		if !probe.AdvancedAllowed(key, req.ExpectedModel) || slices.Contains(req.AdvancedTests[:index], key) {
			return "", fmt.Errorf("invalid advanced test: %s", key)
		}
	}
	if len(req.AdvancedTests) > 0 {
		if req.ContextLength == "" {
			req.ContextLength = probe.DefaultContextLen
		}
		if probe.ContextTokens(req.ContextLength) == 0 {
			return "", fmt.Errorf("invalid context length")
		}
	}
	runID := fmt.Sprintf("run_%d", time.Now().UnixNano())
	ctx, cancel := context.WithCancel(context.Background())
	ar := &activeRun{id: runID, cancel: cancel}
	rn.mu.Lock()
	rn.runs[runID] = ar
	rn.mu.Unlock()
	go rn.execute(ctx, ar, *ch, req)
	return runID, nil
}

func (rn *Runner) Cancel(runID string) bool {
	rn.mu.Lock()
	ar, ok := rn.runs[runID]
	rn.mu.Unlock()
	if !ok {
		return false
	}
	ar.mu.Lock()
	defer ar.mu.Unlock()
	if ar.done {
		return false
	}
	ar.cancel()
	return true
}

func (rn *Runner) Subscribe(runID string) (<-chan Event, []Event, bool, bool) {
	rn.mu.Lock()
	ar, ok := rn.runs[runID]
	rn.mu.Unlock()
	if !ok {
		return nil, nil, true, false
	}
	ch, backlog, done := ar.subscribe()
	return ch, backlog, done, true
}

func (rn *Runner) Unsubscribe(runID string, channel <-chan Event) {
	rn.mu.Lock()
	run := rn.runs[runID]
	rn.mu.Unlock()
	if run == nil || channel == nil {
		return
	}
	run.mu.Lock()
	defer run.mu.Unlock()
	for index, subscriber := range run.subs {
		if subscriber == channel {
			run.subs = slices.Delete(run.subs, index, index+1)
			close(subscriber)
			return
		}
	}
}

func (rn *Runner) expireAfter(run *activeRun, retention time.Duration) {
	time.AfterFunc(retention, func() {
		rn.mu.Lock()
		defer rn.mu.Unlock()
		if rn.runs[run.id] == run {
			delete(rn.runs, run.id)
		}
	})
}

func channelConfig(ch store.Channel) provider.ChannelConfig {
	return provider.ChannelConfig{
		ID: ch.ID, Name: ch.Name, Brand: ch.Brand, Proto: ch.Proto, BaseURL: ch.BaseURL,
		APIKey: ch.APIKey, AuthMode: ch.AuthMode, TimeoutSec: ch.TimeoutSec, CustomHeaders: ch.CustomHeaders,
		ModelsPath: ch.ModelsPath, ChatPath: ch.ChatPath,
	}
}

func (rn *Runner) execute(ctx context.Context, ar *activeRun, ch store.Channel, req AuditRequest) {
	defer rn.expireAfter(ar, runRetention)
	defer ar.cancel()
	cfg := channelConfig(ch)
	var drawSpec probe.DrawPromptSpec
	drawTimeoutSec := probe.DefaultDrawTimeoutSec
	pending := make([]string, 0, 2)
	for _, kind := range []string{"2d", "3d"} {
		if req.PelicanMode == kind || req.PelicanMode == "both" {
			pending = append(pending, kind)
		}
	}
	if len(pending) > 0 {
		if settings, err := rn.store.GetSettings(); err == nil {
			drawTimeoutSec = probe.ResolveDrawTimeoutSec(settings[probe.DrawTimeoutSettingKey])
		}
		if strings.TrimSpace(req.DrawPromptTitle) != "" {
			drawSpec = probe.BuildDrawPrompts(req.DrawPromptMode, req.DrawPromptTitle)
		} else {
			drawSpec = probe.RollDrawPrompt(req.DrawPromptMode)
		}
	}
	rec := store.Record{
		ID: fmt.Sprintf("rec_%d", time.Now().UnixNano()), ChannelID: ch.ID, ChannelName: ch.Name, Brand: ch.Brand, CustomIcon: ch.CustomIcon,
		ScheduleID: req.ScheduleID, Proto: ch.Proto, BaseURL: ch.BaseURL, DeclaredModel: req.Model, ExpectedModel: req.ExpectedModel, EffortUsed: req.Effort,
		StreamSmooth: true, TokenizerOK: true, FPStatus: "skipped", FPSprite: ch.Brand, FPVerdict: "未检测指纹", CacheHitPct: -1,
		PelicanMode: req.PelicanMode, DrawPromptMode: drawSpec.Mode, DrawPromptTitle: drawSpec.Title, ContextLength: req.ContextLength, CreatedAt: time.Now().Format(time.RFC3339),
	}
	rn.logger.Info("audit", fmt.Sprintf("开始检测 [%s] %s", ch.Name, req.Model), map[string]any{
		"runId": ar.id, "proto": ch.Proto, "expectedModel": req.ExpectedModel, "effort": req.Effort, "drawMode": drawSpec.Mode, "drawTitle": drawSpec.Title,
	})
	ar.stage("started", "正在直连采样…")
	var usage provider.Usage
	var usageMu sync.Mutex
	client := rn.client.WithCallScope(3, func(counts provider.Usage) {
		usageMu.Lock()
		usage.Add(counts)
		usageMu.Unlock()
	})
	ar.stage("speed", "正在测量回复速度…")
	coreSpeed := req.SpeedRounds > 0
	coreChecks := req.FPRounds > 0 || req.CheckHealth == nil || *req.CheckHealth || req.CheckTools
	if !coreSpeed && !coreChecks && len(pending) == 0 && len(req.AdvancedTests) == 0 {
		ar.emit("error", map[string]any{"error": "at least one check must be enabled"})
		return
	}
	var speed probe.SpeedResult
	var speedErr error
	if coreSpeed {
		speed, speedErr = probe.RunSpeed(ctx, client, cfg, req.Model, req.Effort, req.SpeedRounds, nil)
	}
	if ctx.Err() != nil {
		ar.emit("cancelled", map[string]any{"message": "已取消本次检测"})
		return
	}
	rec.TTFTText, rec.TTFTThink = speed.TTFTText, speed.TTFTThink
	rec.ThinkDur, rec.OutDur, rec.TotalSec = speed.ThinkDur, speed.OutDur, speed.TotalSec
	rec.TPS, rec.StreamSmooth, rec.Cadence, rec.ReturnedModel = speed.TPS, speed.StreamSmooth, speed.Cadence, speed.ReturnedModel
	health := req.CheckHealth == nil || *req.CheckHealth
	if health && coreSpeed {
		item := probe.EvaluateProtocolCheck(cfg.Proto, speed.LastCall, cfg.APIKey)
		rec.HealthChecks = append(rec.HealthChecks, item)
		ar.emit("health_item", item)
	}
	if speedErr != nil && coreSpeed && (req.FPRounds == 0 || errors.Is(speedErr, probe.ErrEmptySpeedResult)) {
		ar.emit("error", map[string]any{"error": speedErr.Error()})
		return
	}
	ar.stage("checks", "正在核对模型和接口表现…")
	if coreChecks {
		rn.runChecks(ctx, ar, req, cfg, client, health, &rec)
	}
	if ctx.Err() != nil {
		ar.emit("cancelled", map[string]any{"message": "已取消本次检测"})
		return
	}
	if speedErr != nil && coreSpeed && len(rec.Candidates) == 0 {
		ar.emit("error", map[string]any{"error": speedErr.Error()})
		return
	}
	if rec.ReturnedModel == "" {
		rec.ReturnedModel = req.Model
	}
	if len(req.AdvancedTests) > 0 {
		rec.AdvancedTests = runAdvancedItems(ctx, ar, cfg, client, req)
		if ctx.Err() != nil {
			ar.emit("cancelled", map[string]string{"message": "已取消本次检测"})
			return
		}
	}
	usageMu.Lock()
	rec.TotalInputTokens, rec.TotalOutputTokens, rec.TotalCachedTokens = usage.InputTokens, usage.OutputTokens, usage.CachedTokens
	usageMu.Unlock()
	rn.drawMu.Lock()
	saved, err := rn.store.SaveRecord(rec)
	if err != nil {
		rn.drawMu.Unlock()
		ar.emit("error", map[string]any{"error": err.Error()})
		return
	}
	attempts := make([]*drawAttempt, 0, len(pending))
	for _, kind := range pending {
		attempts = append(attempts, rn.beginDrawLocked(ctx, drawKey{saved.ID, kind}, ar))
	}
	ar.emit("core_ready", map[string]any{"record": saved, "pendingPelican": pending})
	rn.drawMu.Unlock()
	if len(pending) == 0 {
		ar.emit("completed", saved)
		return
	}
	ar.stage("drawing", "检测结果已保存，正在绘图…")
	results := make(chan error, len(attempts))
	for _, attempt := range attempts {
		go func() {
			result := rn.draw(attempt, req, cfg, drawSpec, drawTimeoutSec, 2)
			_, err := rn.finishDraw(attempt, result)
			results <- err
		}()
	}
	var patchErr error
	for range attempts {
		if err := <-results; err != nil && !errors.Is(err, ErrDrawSuperseded) {
			patchErr = err
		}
	}
	for _, attempt := range attempts {
		<-attempt.done
	}
	for {
		rn.drawMu.Lock()
		var pending <-chan struct{}
		for _, attempt := range attempts {
			if current := rn.draws[attempt.key]; current != nil && current != attempt {
				pending = current.done
				break
			}
		}
		rn.drawMu.Unlock()
		if pending == nil {
			break
		}
		<-pending
	}
	if ctx.Err() != nil {
		ar.emit("cancelled", map[string]any{"message": "已取消剩余绘图"})
		return
	}
	if patchErr != nil {
		ar.emit("error", map[string]any{"error": patchErr.Error()})
		return
	}
	rn.drawMu.Lock()
	defer rn.drawMu.Unlock()
	latest, err := rn.store.GetRecord(saved.ID)
	if err != nil {
		ar.emit("error", map[string]any{"error": err.Error()})
	} else if latest == nil {
		ar.emit("error", map[string]any{"error": "未找到绘图对应的检测记录"})
	} else {
		ar.emit("completed", *latest)
	}
}

func (rn *Runner) runChecks(ctx context.Context, ar *activeRun, req AuditRequest, cfg provider.ChannelConfig, client *provider.Client, health bool, rec *store.Record) {
	var group sync.WaitGroup
	var recordMu sync.Mutex
	if req.FPRounds > 0 {
		group.Go(func() {
			fp, err := probe.RunFingerprint(ctx, rn.fpMgr, client, cfg, req.Model, req.ExpectedModel, req.Effort, req.FPRounds, req.FPForceLow, req.Tokenizer, rn.logger, func(update probe.SampleUpdate) { ar.emit("sample", update) })
			if err != nil {
				rn.logger.Warn("fingerprint", "指纹采样失败", map[string]any{"error": err.Error()})
				return
			}
			rec.FPStatus, rec.FPConfidence, rec.FPDeclaredPct = fp.Status, fp.Confidence, fp.DeclaredPct
			rec.FPMatchModel, rec.FPMatchFamily, rec.FPSprite, rec.FPSeed = fp.MatchModel, fp.MatchFamily, fp.Sprite, fp.Seed
			rec.TokenizerOK, rec.FPVerdict, rec.Samples, rec.Candidates = fp.TokenizerOK, fp.Verdict, fp.Samples, fp.Candidates
			if rec.ReturnedModel == "" {
				rec.ReturnedModel = fp.ReturnedModel
			}
		})
	}
	type check func(context.Context, *provider.Client, provider.ChannelConfig, string) (store.HealthCheckItem, provider.Usage)
	var checks []check
	cacheHit, cacheSpeedup := -1.0, 0.0
	if health {
		checks = append(checks, probe.RunParamsCheck, probe.RunHierarchyCheck, func(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model string) (store.HealthCheckItem, provider.Usage) {
			item, hit, speedup, usage := probe.RunCacheCheck(ctx, client, cfg, model)
			recordMu.Lock()
			cacheHit, cacheSpeedup = hit, speedup
			recordMu.Unlock()
			return item, usage
		})
	}
	if req.CheckTools {
		checks = append(checks, probe.RunToolsAndJSONCheck)
	}
	items := make([]store.HealthCheckItem, len(checks))
	for index, runCheck := range checks {
		group.Go(func() {
			item, _ := runCheck(ctx, client, cfg, req.Model)
			recordMu.Lock()
			items[index] = item
			recordMu.Unlock()
			if ctx.Err() == nil {
				ar.emit("health_item", items[index])
			}
		})
	}
	group.Wait()
	if health {
		recordMu.Lock()
		rec.CacheHitPct, rec.CacheSpeedupPct = cacheHit, cacheSpeedup
		recordMu.Unlock()
	}
	rec.HealthChecks = append(rec.HealthChecks, items...)
}

func runAdvancedItems(ctx context.Context, ar *activeRun, cfg provider.ChannelConfig, client *provider.Client, req AuditRequest) []store.AdvancedTestItem {
	items := make([]store.AdvancedTestItem, 0, len(req.AdvancedTests))
	for _, key := range req.AdvancedTests {
		if ctx.Err() != nil {
			break
		}
		ar.emit("adv_item_start", map[string]string{"key": key, "name": probe.AdvancedName(key)})
		var item store.AdvancedTestItem
		switch key {
		case "tokenizer":
			item = probe.RunTokenizerFingerprintWithProgress(ctx, client, cfg, req.Model, func(done, total int, label string) {
				ar.emit("adv_progress", map[string]any{"key": key, "done": done, "total": total, "label": label})
			})
		case "multi_needle":
			item = probe.RunMultiNeedle(ctx, client, cfg, req.Model, req.Effort, req.ContextLength)
		case "ifbench":
			item = probe.RunIFBench(ctx, client, cfg, req.Model, req.Effort)
		case "multi_if":
			item = probe.RunMultiIF(ctx, client, cfg, req.Model, req.Effort)
		case "knowledge_cutoff":
			item = probe.RunKnowledgeCutoff(ctx, client, cfg, req.Model, req.Effort)
		case "native_audio":
			item = probe.RunNativeAudio(ctx, client, cfg, req.Model, req.Effort)
		}
		items = append(items, item)
		ar.emit("adv_item_done", item)
	}
	return items
}

var ErrDrawSuperseded = errors.New("绘图已被新的重试替代")

type drawKey struct {
	recordID, kind string
}

type drawAttempt struct {
	key          drawKey
	ctx          context.Context
	cancel       context.CancelFunc
	run          *activeRun
	done         chan struct{}
	previousDone []<-chan struct{}
}

func (rn *Runner) beginDrawLocked(parent context.Context, key drawKey, run *activeRun) *drawAttempt {
	ctx, cancel := context.WithCancel(parent)
	attempt := &drawAttempt{key: key, ctx: ctx, cancel: cancel, run: run, done: make(chan struct{})}
	if old := rn.draws[key]; old != nil {
		old.cancel()
		attempt.run = old.run
		attempt.previousDone = append(attempt.previousDone, old.done)
		attempt.previousDone = append(attempt.previousDone, old.previousDone...)
		if old.run != nil {
			old.run.mu.Lock()
			old.run.clearProgress(key.kind)
			old.run.mu.Unlock()
		}
	}
	rn.draws[key] = attempt
	return attempt
}

func (rn *Runner) RetryDraw(ctx context.Context, record store.Record, kind, effort string, cfg provider.ChannelConfig, spec probe.DrawPromptSpec, timeout int) (*store.Record, error) {
	rn.drawMu.Lock()
	if spec.Mode != record.DrawPromptMode || spec.Title != record.DrawPromptTitle {
		if err := rn.store.UpdateRecordDrawMeta(record.ID, spec.Mode, spec.Title); err != nil {
			rn.drawMu.Unlock()
			return nil, err
		}
	}
	attempt := rn.beginDrawLocked(ctx, drawKey{record.ID, kind}, nil)
	rn.drawMu.Unlock()
	req := AuditRequest{Model: record.DeclaredModel, Effort: effort}
	result := rn.draw(attempt, req, cfg, spec, timeout, 1)
	for _, previous := range attempt.previousDone {
		<-previous
	}
	return rn.finishDraw(attempt, result)
}

func (rn *Runner) emitDraw(attempt *drawAttempt, eventType string, payload any) {
	rn.drawMu.Lock()
	defer rn.drawMu.Unlock()
	if rn.draws[attempt.key] == attempt && attempt.ctx.Err() == nil && attempt.run != nil {
		attempt.run.emit(eventType, payload)
	}
}

func (rn *Runner) finishDraw(attempt *drawAttempt, result drawResult) (*store.Record, error) {
	rn.drawMu.Lock()
	defer rn.drawMu.Unlock()
	defer attempt.cancel()
	key, counts := attempt.key, result.usage
	current := rn.draws[key] == attempt
	defer close(attempt.done)
	if current {
		delete(rn.draws, key)
	}
	if !current || attempt.ctx.Err() != nil {
		if err := rn.store.AddRecordUsage(key.recordID, counts.InputTokens, counts.OutputTokens, counts.CachedTokens); err != nil {
			return nil, err
		}
		if !current {
			return nil, ErrDrawSuperseded
		}
		return nil, attempt.ctx.Err()
	}
	updated, err := rn.store.UpdateRecordPelicanUsage(key.recordID, key.kind, result.content, result.duration, result.nodes, result.message, counts.InputTokens, counts.OutputTokens, counts.CachedTokens)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, errors.New("未找到绘图对应的检测记录")
	}
	if attempt.run != nil {
		state := "done"
		if result.message != "" {
			state = "error"
		}
		attempt.run.emit("pelican_update", map[string]any{"record": updated, "kind": key.kind, "state": state, "time": result.duration, "nodes": result.nodes, "ok": result.message == "", "error": result.message})
	}
	return updated, nil
}

type drawResult struct {
	content, message string
	duration         float64
	nodes            int
	usage            provider.Usage
}

func (rn *Runner) draw(owner *drawAttempt, req AuditRequest, cfg provider.ChannelConfig, spec probe.DrawPromptSpec, timeout, tries int) drawResult {
	ctx, kind := owner.ctx, owner.key.kind
	var result drawResult
	client := rn.client.WithCallScope(0, func(usage provider.Usage) {
		if usage.InputTokens >= 0 && usage.OutputTokens >= 0 && usage.CachedTokens >= 0 && usage.CachedTokens <= usage.InputTokens {
			result.usage.Add(usage)
		}
	})
	var progress func(probe.PelicanProgress)
	if owner.run != nil {
		progress = func(update probe.PelicanProgress) { rn.emitDraw(owner, "pelican_progress", update) }
		rn.emitDraw(owner, "pelican", map[string]any{"kind": kind, "state": "running", "ok": false, "title": spec.Title})
	}
	var err error
	for attempt := 0; attempt < tries; attempt++ {
		if ctx.Err() != nil {
			return result
		}
		if attempt > 0 {
			rn.logger.Warn("draw", "绘图首轮失败，准备重试", map[string]any{"kind": kind, "error": err.Error(), "model": req.Model})
			select {
			case <-time.After(600 * time.Millisecond):
			case <-ctx.Done():
				return result
			}
		}
		var duration float64
		if kind == "2d" {
			result.content, duration, result.nodes, err = probe.RunPelican2DWithProgress(ctx, client, cfg, req.Model, req.Effort, timeout, progress, spec.Prompt2D)
		} else {
			result.content, duration, err = probe.RunPelican3DWithProgress(ctx, client, cfg, req.Model, req.Effort, timeout, progress, spec.Prompt3D)
		}
		result.duration += duration
		if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
			break
		}
	}
	meta := map[string]any{"kind": kind, "model": req.Model, "nodes": result.nodes, "sec": result.duration}
	if err != nil {
		result.message = err.Error()
		rn.logger.Error("draw", "绘图失败："+result.message, meta)
	} else {
		rn.logger.Info("draw", "绘图完成："+spec.Title, meta)
	}
	return result
}
