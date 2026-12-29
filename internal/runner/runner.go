package runner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/store"
)

// AuditRequest configures a live direct audit against one channel + model.
type AuditRequest struct {
	ChannelID      string `json:"channelId"`
	Model          string `json:"model"`
	ExpectedModel  string `json:"expectedModel"` // optional Dubias reference model override
	Effort         string `json:"effort"`        // default | off | low | medium | high | xhigh
	SpeedRounds    int    `json:"speedRounds"`   // 1..3
	FPRounds       int    `json:"fpRounds"`      // 0..3 (0 skips)
	FPForceLow     bool   `json:"fpForceLow"`
	Tokenizer      bool   `json:"tokenizer"`
	PelicanMode     string `json:"pelicanMode"`     // 2d | 3d | both | off
	DrawPromptMode  string `json:"drawPromptMode"`  // random | pelican
	DrawPromptTitle string `json:"drawPromptTitle"` // optional pre-rolled prompt title from UI
}

// Event is pushed over SSE to the browser in real time.
type Event struct {
	Type    string `json:"type"` // stage | speed_delta | sample | pelican | completed | error | cancelled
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

func (r *activeRun) broadcast(ev Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, ev)
	for _, ch := range r.subs {
		select {
		case ch <- ev:
		default:
		}
	}
	if ev.Type == "completed" || ev.Type == "error" || ev.Type == "cancelled" {
		r.done = true
		for _, ch := range r.subs {
			close(ch)
		}
		r.subs = nil
	}
}

func (r *activeRun) subscribe() (<-chan Event, []Event, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	backlog := make([]Event, len(r.events))
	copy(backlog, r.events)
	if r.done {
		return nil, backlog, true
	}
	ch := make(chan Event, 64)
	r.subs = append(r.subs, ch)
	return ch, backlog, false
}

// Runner orchestrates live direct audits and streams SSE events.
type Runner struct {
	store  *store.Store
	client *provider.Client
	fpMgr  *probe.FingerprintManager
	logger *logger.Logger

	mu   sync.Mutex
	runs map[string]*activeRun
}

func New(st *store.Store, client *provider.Client, fpMgr *probe.FingerprintManager, lg *logger.Logger) *Runner {
	return &Runner{
		store:  st,
		client: client,
		fpMgr:  fpMgr,
		logger: lg,
		runs:   map[string]*activeRun{},
	}
}

func (rn *Runner) Start(req AuditRequest) (string, error) {
	ch, err := rn.store.GetChannel(req.ChannelID)
	if err != nil {
		return "", err
	}
	if ch == nil {
		return "", fmt.Errorf("channel not found: %s", req.ChannelID)
	}
	if req.Model == "" {
		if len(ch.Models) > 0 {
			req.Model = ch.Models[0]
		} else {
			return "", fmt.Errorf("no model selected")
		}
	}
	if req.Effort == "" {
		req.Effort = "high"
	}
	if req.SpeedRounds <= 0 {
		req.SpeedRounds = 1
	}
	if req.FPRounds < 0 {
		req.FPRounds = 0
	}
	if req.FPRounds > 3 {
		req.FPRounds = 3
	}
	if req.PelicanMode == "" {
		req.PelicanMode = "both"
	}
	if req.DrawPromptMode != probe.DrawModePelican {
		req.DrawPromptMode = probe.DrawModeRandom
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

func (rn *Runner) execute(ctx context.Context, ar *activeRun, ch store.Channel, req AuditRequest) {
	pCfg := provider.ChannelConfig{
		ID:            ch.ID,
		Name:          ch.Name,
		Brand:         ch.Brand,
		Proto:         ch.Proto,
		BaseURL:       ch.BaseURL,
		APIKey:        ch.APIKey,
		AuthMode:      ch.AuthMode,
		TimeoutSec:    ch.TimeoutSec,
		CustomHeaders: ch.CustomHeaders,
		ModelsPath:    ch.ModelsPath,
		ChatPath:      ch.ChatPath,
	}

	var drawSpec probe.DrawPromptSpec
	drawTimeoutSec := probe.DefaultDrawTimeoutSec
	if req.PelicanMode != "off" {
		if settings, sErr := rn.store.GetSettings(); sErr == nil {
			drawTimeoutSec = probe.ResolveDrawTimeoutSec(settings[probe.DrawTimeoutSettingKey])
		}
		if strings.TrimSpace(req.DrawPromptTitle) != "" {
			drawSpec = probe.BuildDrawPrompts(req.DrawPromptMode, req.DrawPromptTitle)
		} else {
			drawSpec = probe.RollDrawPrompt(req.DrawPromptMode)
		}
	}

	rec := store.Record{
		ID:              fmt.Sprintf("rec_%d", time.Now().UnixNano()),
		ChannelID:       ch.ID,
		ChannelName:     ch.Name,
		Brand:           ch.Brand,
		CustomIcon:      ch.CustomIcon,
		Proto:           ch.Proto,
		BaseURL:         ch.BaseURL,
		DeclaredModel:   req.Model,
		ExpectedModel:   req.ExpectedModel,
		EffortUsed:      req.Effort,
		StreamSmooth:    true,
		TokenizerOK:     true,
		FPStatus:        "skipped",
		FPSprite:        ch.Brand,
		FPVerdict:       "未检测指纹",
		PelicanMode:     req.PelicanMode,
		DrawPromptMode:  drawSpec.Mode,
		DrawPromptTitle: drawSpec.Title,
		CreatedAt:       time.Now().Format(time.RFC3339),
	}
	rn.logger.Info("audit", fmt.Sprintf("开始检测 [%s] %s", ch.Name, req.Model), map[string]any{
		"runId":          ar.id,
		"proto":          ch.Proto,
		"expectedModel":  req.ExpectedModel,
		"effort":         req.Effort,
		"drawMode":       drawSpec.Mode,
		"drawTitle":      drawSpec.Title,
	})

	// Phase 1 (Core): Speed + Fingerprint complete and render immediately as `core_ready`.
	// Phase 2 (Async): Pelican 2D/3D start right after Speed completes and patch the saved record via `pelican_update`.
	ar.broadcast(Event{Type: "stage", RunID: ar.id, Payload: map[string]any{"stage": "started", "message": "正在直连采样…"}})

	var coreWG sync.WaitGroup
	var pelicanWG sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	speedDone := make(chan struct{})
	recordSaved := make(chan struct{})
	var savedOK bool

	want2D := req.PelicanMode == "2d" || req.PelicanMode == "both"
	want3D := req.PelicanMode == "3d" || req.PelicanMode == "both"
	done2D := false
	done3D := false

	// 1. Speed probe
	coreWG.Add(1)
	go func() {
		defer coreWG.Done()
		defer close(speedDone)
		sp, err := probe.RunSpeed(ctx, rn.client, pCfg, req.Model, req.Effort, req.SpeedRounds, nil)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			ar.broadcast(Event{Type: "stage", RunID: ar.id, Payload: map[string]any{"stage": "speed_error", "error": err.Error()}})
			return
		}
		rec.TTFTText = sp.TTFTText
		rec.TTFTThink = sp.TTFTThink
		rec.ThinkDur = sp.ThinkDur
		rec.OutDur = sp.OutDur
		rec.TotalSec = sp.TotalSec
		rec.TPS = sp.TPS
		rec.StreamSmooth = sp.StreamSmooth
		rec.Cadence = sp.Cadence
		if rec.ReturnedModel == "" && sp.ReturnedModel != "" {
			rec.ReturnedModel = sp.ReturnedModel
		}
		ar.broadcast(Event{Type: "stage", RunID: ar.id, Payload: map[string]any{"stage": "speed_done", "speed": sp}})
	}()

	// 2. Dubias Fingerprint probe
	if req.FPRounds > 0 {
		coreWG.Add(1)
		go func() {
			defer coreWG.Done()
			fpRes, err := probe.RunFingerprint(ctx, rn.fpMgr, rn.client, pCfg, req.Model, req.ExpectedModel, req.Effort, req.FPRounds, req.FPForceLow, req.Tokenizer, rn.logger, func(u probe.SampleUpdate) {
				ar.broadcast(Event{Type: "sample", RunID: ar.id, Payload: u})
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				return
			}
			rec.FPStatus = fpRes.Status
			rec.FPConfidence = fpRes.Confidence
			rec.FPDeclaredPct = fpRes.DeclaredPct
			rec.FPMatchModel = fpRes.MatchModel
			rec.FPMatchFamily = fpRes.MatchFamily
			rec.FPSprite = fpRes.Sprite
			rec.FPSeed = fpRes.Seed
			rec.TokenizerOK = fpRes.TokenizerOK
			rec.FPVerdict = fpRes.Verdict
			rec.Samples = fpRes.Samples
			rec.Candidates = fpRes.Candidates
			if rec.ReturnedModel == "" && fpRes.ReturnedModel != "" {
				rec.ReturnedModel = fpRes.ReturnedModel
			}
		}()
	}

	isNoRetryErr := func(err error) bool {
		return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
	}

	// 3. Pelican 2D SVG probe (waits for speed probe, never blocks core_ready)
	if want2D {
		pelicanWG.Add(1)
		go func() {
			defer pelicanWG.Done()
			select {
			case <-speedDone:
			case <-ctx.Done():
				return
			}
			ar.broadcast(Event{Type: "pelican", RunID: ar.id, Payload: map[string]any{"kind": "2d", "state": "running", "ok": false, "title": drawSpec.Title}})
			svg, dur, nodes, err := probe.RunPelican2D(ctx, rn.client, pCfg, req.Model, req.Effort, drawTimeoutSec, drawSpec.Prompt2D)
			if err != nil && !isNoRetryErr(err) && ctx.Err() == nil {
				log.Printf("draw 2d attempt 1 failed (%s): %v — retrying once", req.Model, err)
				rn.logger.Warn("draw", fmt.Sprintf("2D 绘图首轮失败 (%s)，准备重试", drawSpec.Title), map[string]any{"error": err.Error(), "model": req.Model})
				select {
				case <-time.After(600 * time.Millisecond):
				case <-ctx.Done():
					return
				}
				svg2, dur2, nodes2, err2 := probe.RunPelican2D(ctx, rn.client, pCfg, req.Model, req.Effort, drawTimeoutSec, drawSpec.Prompt2D)
				dur += dur2
				if err2 == nil {
					svg, nodes, err = svg2, nodes2, nil
				} else {
					err = err2
				}
			}

			errMsg := ""
			state := "done"
			if err != nil {
				errMsg = err.Error()
				state = "error"
				log.Printf("draw 2d error (%s): %v", req.Model, err)
				rn.logger.Error("draw", fmt.Sprintf("2D 绘图失败 (%s): %s", drawSpec.Title, errMsg), map[string]any{"model": req.Model, "sec": dur})
			} else {
				rn.logger.Info("draw", fmt.Sprintf("2D 绘图完成 (%s, %d 节点, %.1fs)", drawSpec.Title, nodes, dur), map[string]any{"model": req.Model, "nodes": nodes, "sec": dur})
			}

			mu.Lock()
			rec.Pelican2DTime = dur
			if err == nil {
				rec.Pelican2DSVG = svg
				rec.Pelican2DNodes = nodes
				rec.Pelican2DError = ""
			} else {
				rec.Pelican2DError = errMsg
			}
			done2D = true
			mu.Unlock()

			<-recordSaved
			mu.Lock()
			canUpdate := savedOK
			mu.Unlock()
			if canUpdate {
				updated, uErr := rn.store.UpdateRecordPelican(rec.ID, "2d", svg, dur, nodes, errMsg)
				if uErr != nil {
					log.Printf("update pelican 2d db error (%s): %v", rec.ID, uErr)
				}
				ar.broadcast(Event{Type: "pelican_update", RunID: ar.id, Payload: map[string]any{
					"record": updated,
					"kind":   "2d",
					"state":  state,
					"time":   dur,
					"nodes":  nodes,
					"ok":     err == nil,
					"error":  errMsg,
				}})
			}
		}()
	}

	// 4. Pelican 3D HTML probe (waits for speed probe, never blocks core_ready)
	if want3D {
		pelicanWG.Add(1)
		go func() {
			defer pelicanWG.Done()
			select {
			case <-speedDone:
			case <-ctx.Done():
				return
			}
			ar.broadcast(Event{Type: "pelican", RunID: ar.id, Payload: map[string]any{"kind": "3d", "state": "running", "ok": false, "title": drawSpec.Title}})
			html, dur, err := probe.RunPelican3D(ctx, rn.client, pCfg, req.Model, req.Effort, drawTimeoutSec, drawSpec.Prompt3D)
			if err != nil && !isNoRetryErr(err) && ctx.Err() == nil {
				log.Printf("draw 3d attempt 1 failed (%s): %v — retrying once", req.Model, err)
				rn.logger.Warn("draw", fmt.Sprintf("3D 绘图首轮失败 (%s)，准备重试", drawSpec.Title), map[string]any{"error": err.Error(), "model": req.Model})
				select {
				case <-time.After(600 * time.Millisecond):
				case <-ctx.Done():
					return
				}
				html2, dur2, err2 := probe.RunPelican3D(ctx, rn.client, pCfg, req.Model, req.Effort, drawTimeoutSec, drawSpec.Prompt3D)
				dur += dur2
				if err2 == nil {
					html, err = html2, nil
				} else {
					err = err2
				}
			}

			errMsg := ""
			state := "done"
			if err != nil {
				errMsg = err.Error()
				state = "error"
				log.Printf("draw 3d error (%s): %v", req.Model, err)
				rn.logger.Error("draw", fmt.Sprintf("3D 绘图失败 (%s): %s", drawSpec.Title, errMsg), map[string]any{"model": req.Model, "sec": dur})
			} else {
				rn.logger.Info("draw", fmt.Sprintf("3D 绘图完成 (%s, %.1fs)", drawSpec.Title, dur), map[string]any{"model": req.Model, "sec": dur})
			}

			mu.Lock()
			rec.Pelican3DTime = dur
			if err == nil {
				rec.Pelican3DHTML = html
				rec.Pelican3DError = ""
			} else {
				rec.Pelican3DError = errMsg
			}
			done3D = true
			mu.Unlock()

			<-recordSaved
			mu.Lock()
			canUpdate := savedOK
			mu.Unlock()
			if canUpdate {
				updated, uErr := rn.store.UpdateRecordPelican(rec.ID, "3d", html, dur, 0, errMsg)
				if uErr != nil {
					log.Printf("update pelican 3d db error (%s): %v", rec.ID, uErr)
				}
				ar.broadcast(Event{Type: "pelican_update", RunID: ar.id, Payload: map[string]any{
					"record": updated,
					"kind":   "3d",
					"state":  state,
					"time":   dur,
					"ok":     err == nil,
					"error":  errMsg,
				}})
			}
		}()
	}

	coreWG.Wait()

	if ctx.Err() != nil {
		close(recordSaved)
		pelicanWG.Wait()
		ar.broadcast(Event{Type: "cancelled", RunID: ar.id, Payload: map[string]any{"message": "已取消本次检测"}})
		return
	}

	mu.Lock()
	if rec.ReturnedModel == "" {
		rec.ReturnedModel = req.Model
	}
	noCoreData := rec.TotalSec == 0 && len(rec.Candidates) == 0 && firstErr != nil
	errToSend := firstErr
	snapshot := rec
	pendingPelican := make([]string, 0, 2)
	if want2D && !done2D {
		pendingPelican = append(pendingPelican, "2d")
	}
	if want3D && !done3D {
		pendingPelican = append(pendingPelican, "3d")
	}
	mu.Unlock()

	if noCoreData {
		close(recordSaved)
		pelicanWG.Wait()
		ar.broadcast(Event{Type: "error", RunID: ar.id, Payload: map[string]any{"error": errToSend.Error()}})
		return
	}

	saved, err := rn.store.SaveRecord(snapshot)
	if err != nil {
		close(recordSaved)
		pelicanWG.Wait()
		ar.broadcast(Event{Type: "error", RunID: ar.id, Payload: map[string]any{"error": err.Error()}})
		return
	}

	mu.Lock()
	savedOK = true
	mu.Unlock()
	close(recordSaved)

	ar.broadcast(Event{Type: "core_ready", RunID: ar.id, Payload: map[string]any{
		"record":         saved,
		"pendingPelican": pendingPelican,
	}})

	pelicanWG.Wait()

	if ctx.Err() != nil {
		ar.broadcast(Event{Type: "cancelled", RunID: ar.id, Payload: map[string]any{"message": "已取消剩余鹈鹕生成"}})
		return
	}

	finalRec, gErr := rn.store.GetRecord(saved.ID)
	if gErr != nil || finalRec == nil {
		ar.broadcast(Event{Type: "completed", RunID: ar.id, Payload: saved})
		return
	}
	ar.broadcast(Event{Type: "completed", RunID: ar.id, Payload: *finalRec})
}
