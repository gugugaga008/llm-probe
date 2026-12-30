package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modellens/internal/config"
	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/runner"
	"modellens/internal/scheduler"
	"modellens/internal/store"
)

type Server struct {
	store       *store.Store
	client      *provider.Client
	fpMgr       *probe.FingerprintManager
	runner      *runner.Runner
	plans       *scheduler.Scheduler
	logger      *logger.Logger
	isolatedDir string
	staticFS    fs.FS
	basePath    string
	auth        *authState
}

func NewServer(st *store.Store, client *provider.Client, fpMgr *probe.FingerprintManager, rn *runner.Runner, plans *scheduler.Scheduler, lg *logger.Logger, isolatedDir string, staticFS fs.FS) *Server {
	return &Server{
		store:       st,
		client:      client,
		fpMgr:       fpMgr,
		runner:      rn,
		plans:       plans,
		logger:      lg,
		isolatedDir: isolatedDir,
		staticFS:    staticFS,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/channels", s.handleListChannels)
	mux.HandleFunc("POST /api/channels", s.handleCreateChannel)
	mux.HandleFunc("PUT /api/channels/{id}", s.handleUpdateChannel)
	mux.HandleFunc("DELETE /api/channels/{id}", s.handleDeleteChannel)

	mux.HandleFunc("POST /api/channels/detect-protocol", s.handleDetectProtocol)
	mux.HandleFunc("POST /api/channels/fetch-models", s.handleFetchModels)
	mux.HandleFunc("POST /api/channels/test-models", s.handleTestModels)

	mux.HandleFunc("POST /api/audits", s.handleStartAudit)
	mux.HandleFunc("GET /api/audits/{id}/events", s.handleAuditEvents)
	mux.HandleFunc("POST /api/audits/{id}/cancel", s.handleCancelAudit)

	mux.HandleFunc("POST /api/advanced-tests", s.handleAdvanced)
	mux.HandleFunc("GET /api/advanced-tests", s.handleAdvanced)
	mux.HandleFunc("GET /api/advanced-tests/{id}", s.handleAdvanced)
	mux.HandleFunc("DELETE /api/advanced-tests/{id}", s.handleAdvanced)
	mux.HandleFunc("GET /api/advanced-tests/{id}/events", s.handleAuditEvents)
	mux.HandleFunc("POST /api/advanced-tests/{id}/cancel", s.handleCancelAudit)

	mux.HandleFunc("GET /api/schedules", s.handleSchedules)
	mux.HandleFunc("POST /api/schedules", s.handleSchedules)
	mux.HandleFunc("POST /api/schedules/preview", s.handleSchedules)
	mux.HandleFunc("POST /api/schedules/test-alert", s.handleSchedules)
	mux.HandleFunc("PUT /api/schedules/{id}", s.handleSchedules)
	mux.HandleFunc("DELETE /api/schedules/{id}", s.handleSchedules)
	mux.HandleFunc("POST /api/schedules/{id}/toggle", s.handleSchedules)
	mux.HandleFunc("POST /api/schedules/{id}/run-now", s.handleSchedules)
	mux.HandleFunc("GET /api/schedules/{id}/runs", s.handleSchedules)

	mux.HandleFunc("GET /api/records", s.handleListRecords)
	mux.HandleFunc("POST /api/records/batch-delete", s.handleBatchDeleteRecords)
	mux.HandleFunc("GET /api/records/{id}", s.handleGetRecord)
	mux.HandleFunc("POST /api/records/{id}/retry-pelican", s.handleRetryPelican)
	mux.HandleFunc("DELETE /api/records/{id}", s.handleDeleteRecord)
	mux.HandleFunc("DELETE /api/records", s.handleClearRecords)

	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("POST /api/settings/detect-proxy", s.handleDetectProxy)
	mux.HandleFunc("POST /api/settings/backup", s.handleBackup)
	mux.HandleFunc("GET /api/fingerprint/models", s.handleListRefModels)
	mux.HandleFunc("POST /api/fingerprint/sync", s.handleSyncFingerprint)

	mux.HandleFunc("GET /api/logs", s.handleGetLogs)
	mux.HandleFunc("GET /api/logs/download", s.handleDownloadLogs)
	mux.HandleFunc("DELETE /api/logs", s.handleClearLogs)
	mux.HandleFunc("GET /api/draw/pool", s.handleGetDrawPool)

	if s.staticFS != nil {
		fileServer := http.FileServer(http.FS(s.staticFS))
		serveIndex := func(w http.ResponseWriter, r *http.Request) {
			indexBytes, readErr := fs.ReadFile(s.staticFS, "index.html")
			if readErr != nil {
				http.NotFound(w, r)
				return
			}
			head := `<head><base href="` + s.basePath + `/">`
			if s.basePath != "" {
				head += `<script>window.__MODELLENS_BASE__="` + s.basePath + `";</script>`
			}
			indexBytes = bytes.Replace(indexBytes, []byte("<head>"), []byte(head), 1)
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(indexBytes)
		}
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "API route not found"})
				return
			}
			cleanPath := strings.Trim(pathpkg.Clean("/"+r.URL.Path), "/")
			if cleanPath == "" || cleanPath == "index.html" {
				serveIndex(w, r)
				return
			}
			info, err := fs.Stat(s.staticFS, cleanPath)
			if strings.HasPrefix(cleanPath, "assets/") {
				if err != nil || info.IsDir() {
					http.NotFound(w, r)
					return
				}
				fileServer.ServeHTTP(w, r)
				return
			}
			if err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
			// SPA fallback for nested client-side routes (/compare, /records/:id, /reports/:id, etc.)
			serveIndex(w, r)
		})
	}

	handler := s.withAccess(withCORS(mux))
	if s.auth != nil {
		handler = http.NewCrossOriginProtection().Handler(handler)
	}
	if s.basePath == "" {
		return handler
	}
	prefixed := http.StripPrefix(s.basePath, handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == s.basePath:
			http.Redirect(w, r, s.basePath+"/", http.StatusMovedPermanently)
		case strings.HasPrefix(r.URL.Path, s.basePath+"/"):
			prefixed.ServeHTTP(w, r)
		default:
			handler.ServeHTTP(w, r)
		}
	})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "http://127.0.0.1") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"stats":       s.store.Stats(),
		"isolatedDir": s.isolatedDir,
		"library":     s.fpMgr.Info(),
	})
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListChannels()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var c store.Channel
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.BaseURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "名称和 Base URL 不能为空"})
		return
	}
	created, err := s.store.CreateChannel(c)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var c store.Channel
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	c.ID = id
	if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.BaseURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "名称和 Base URL 不能为空"})
		return
	}
	updated, err := s.store.UpdateChannel(c)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteChannel(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type probePayload struct {
	BaseURL       string            `json:"baseUrl"`
	APIKey        string            `json:"apiKey"`
	Proto         string            `json:"proto"`
	AuthMode      string            `json:"authMode"`
	TrialModel    string            `json:"trialModel"`
	Models        []string          `json:"models"`
	ModelsPath    string            `json:"modelsPath"`
	ChatPath      string            `json:"chatPath"`
	CustomHeaders map[string]string `json:"customHeaders"`
	TimeoutSec    int               `json:"timeoutSec"`
}

func (p probePayload) toConfig() provider.ChannelConfig {
	return provider.ChannelConfig{
		BaseURL:       p.BaseURL,
		APIKey:        p.APIKey,
		Proto:         p.Proto,
		AuthMode:      p.AuthMode,
		ModelsPath:    p.ModelsPath,
		ChatPath:      p.ChatPath,
		CustomHeaders: p.CustomHeaders,
		TimeoutSec:    p.TimeoutSec,
	}
}

func (s *Server) handleDetectProtocol(w http.ResponseWriter, r *http.Request) {
	var p probePayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先填写 Base URL"})
		return
	}
	results := s.client.DetectProtocols(r.Context(), p.toConfig(), p.TrialModel)
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) handleFetchModels(w http.ResponseWriter, r *http.Request) {
	var p probePayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if strings.TrimSpace(p.BaseURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先填写 Base URL"})
		return
	}
	models, err := s.client.FetchModels(r.Context(), p.toConfig())
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *Server) handleTestModels(w http.ResponseWriter, r *http.Request) {
	var p probePayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if strings.TrimSpace(p.BaseURL) == "" || len(p.Models) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请填写 Base URL 和至少 1 个模型"})
		return
	}
	results := s.client.TestModels(r.Context(), p.toConfig(), p.Models)
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) handleStartAudit(w http.ResponseWriter, r *http.Request) {
	var req runner.AuditRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	runID, err := s.runner.Start(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"runId": runID})
}

func (s *Server) handleAdvanced(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var result any
	var err error
	switch r.Method {
	case http.MethodPost:
		var request runner.AdvancedRequest
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
			return
		}
		runID, startErr := s.runner.StartAdvanced(request)
		if startErr != nil {
			writeJSON(w, 400, map[string]string{"error": startErr.Error()})
			return
		}
		result = map[string]string{"runId": runID}
	case http.MethodDelete:
		err = s.store.DeleteAdvancedRun(id)
		result = map[string]bool{"ok": true}
	default:
		if id == "" {
			result, err = s.store.ListAdvancedRuns()
		} else {
			result, err = s.store.GetAdvancedRun(id)
		}
	}
	writeResult(w, result, err)
}

func writeResult(writer http.ResponseWriter, result any, err error) {
	if err == nil {
		writeJSON(writer, 200, result)
		return
	}
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		status = http.StatusNotFound
	case errors.Is(err, scheduler.ErrBusy), errors.Is(err, scheduler.ErrLimit):
		status = http.StatusConflict
	}
	writeJSON(writer, status, map[string]string{"error": err.Error()})
}

func (s *Server) handleSchedules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var result any
	var err error
	switch r.Pattern {
	case "POST /api/schedules/preview":
		var input store.Schedule
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
			return
		}
		next, problem := scheduler.NextRuns(input, time.Now(), 3)
		if problem != nil {
			result = map[string]any{"valid": false, "nextRuns": []time.Time{}, "error": problem.Error()}
		} else {
			result = map[string]any{"valid": true, "nextRuns": next}
		}
	case "POST /api/schedules/test-alert":
		var input struct {
			store.AlertConfig
			Config       *store.AlertConfig `json:"alertConfig"`
			ScheduleName string             `json:"scheduleName"`
		}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "message": "invalid JSON"})
			return
		}
		if input.Config != nil {
			input.AlertConfig = *input.Config
		}
		if problem := s.plans.TestAlert(r.Context(), input.AlertConfig, input.ScheduleName); problem != nil {
			result = map[string]any{"ok": false, "message": problem.Error()}
		} else {
			result = map[string]any{"ok": true, "message": "测试告警已发送"}
		}
	case "GET /api/schedules":
		result, err = s.store.ListSchedules()
	case "GET /api/schedules/{id}/runs":
		result, err = s.store.ListScheduleRuns(id)
	case "DELETE /api/schedules/{id}":
		err = s.plans.Delete(id)
		result = map[string]bool{"ok": true}
	case "POST /api/schedules/{id}/toggle":
		result, err = s.plans.Toggle(id)
	case "POST /api/schedules/{id}/run-now":
		err = s.plans.RunNow(id)
		result = map[string]any{"ok": true, "message": "已开始采样"}
	default:
		input := store.Schedule{FPRounds: 1, CheckHealth: true, Enabled: true}
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid JSON"})
			return
		}
		result, err = s.plans.Save(id, input)
		if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, scheduler.ErrBusy) {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	writeResult(w, result, err)
}

func advancedRoute(request *http.Request) bool {
	return strings.Contains(request.Pattern, "/advanced-tests/")
}

func (s *Server) handleAuditEvents(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")
	advanced := advancedRoute(r)
	if advanced != strings.HasPrefix(runID, "adv_") {
		writeJSON(w, 404, map[string]string{"error": "run not found"})
		return
	}
	ch, backlog, done, found := s.runner.Subscribe(runID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	defer s.runner.Unsubscribe(runID, ch)

	if _, ok := w.(http.Flusher); !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	controller := http.NewResponseController(w)
	send := func(ev runner.Event) bool {
		var data any = ev
		if advanced {
			data = ev.Payload
		}
		b, err := json.Marshal(data)
		if err != nil || r.Context().Err() != nil {
			return false
		}
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, b)
		return err == nil && controller.Flush() == nil
	}

	for _, ev := range backlog {
		if !send(ev) {
			return
		}
	}
	if done || ch == nil {
		return
	}

	keepAlive := time.NewTicker(20 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || controller.Flush() != nil {
				return
			}
		case ev, open := <-ch:
			if !open || !send(ev) {
				return
			}
		}
	}
}

func (s *Server) handleCancelAudit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ok := advancedRoute(r) == strings.HasPrefix(id, "adv_") && s.runner.Cancel(id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": ok})
}

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListRecordSummaries(200)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleGetRecord(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	rec, err := s.store.GetRecord(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if rec == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleRetryPelican(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body struct {
		Kind       string `json:"kind"`
		Effort     string `json:"effort"`
		Reroll     bool   `json:"reroll"`
		PromptMode string `json:"promptMode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(body.Kind))
	if kind != "2d" && kind != "3d" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "kind 必须是 2d 或 3d"})
		return
	}
	rec, err := s.store.GetRecord(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if rec == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "record not found"})
		return
	}
	ch, err := s.store.GetChannel(rec.ChannelID)
	if err != nil || ch == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "未找到对应的供应商配置，可能已被删除"})
		return
	}
	effort := strings.TrimSpace(body.Effort)
	if effort == "" {
		effort = rec.EffortUsed
	}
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
	if body.Reroll || strings.TrimSpace(rec.DrawPromptTitle) == "" {
		pm := strings.TrimSpace(body.PromptMode)
		if pm == "" {
			pm = rec.DrawPromptMode
		}
		if pm == "" {
			pm = probe.DrawModeRandom
		}
		if body.Reroll && pm == probe.DrawModePelican && strings.TrimSpace(body.PromptMode) == "" {
			pm = probe.DrawModeRandom
		}
		drawSpec = probe.RollDrawPrompt(pm)
	} else {
		pm := rec.DrawPromptMode
		if pm == "" {
			pm = probe.DrawModePelican
		}
		drawSpec = probe.BuildDrawPrompts(pm, rec.DrawPromptTitle)
	}

	drawTimeoutSec := probe.DefaultDrawTimeoutSec
	if settings, sErr := s.store.GetSettings(); sErr == nil {
		drawTimeoutSec = probe.ResolveDrawTimeoutSec(settings[probe.DrawTimeoutSettingKey])
	}

	updated, err := s.runner.RetryDraw(r.Context(), *rec, kind, effort, pCfg, drawSpec, drawTimeoutSec)
	if errors.Is(err, runner.ErrDrawSuperseded) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleBatchDeleteRecords(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil || json.Unmarshal(data, &body) != nil || len(body.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择要删除的记录"})
		return
	}
	for _, id := range body.IDs {
		if strings.TrimSpace(id) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "记录 ID 不能为空"})
			return
		}
	}
	deleted, err := s.store.DeleteRecords(body.IDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": deleted})
}

func (s *Server) handleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteRecord(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleClearRecords(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ClearRecords(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	settings[probe.DrawTimeoutSettingKey] = strconv.Itoa(probe.ResolveDrawTimeoutSec(settings[probe.DrawTimeoutSettingKey]))
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":    settings,
		"stats":       s.store.Stats(),
		"isolatedDir": s.isolatedDir,
		"library":     s.fpMgr.Info(),
		"proxy":       s.client.ProxyStatus(),
	})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var kv map[string]string
	if err := json.NewDecoder(r.Body).Decode(&kv); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if root, ok := kv["backup_dir"]; ok && strings.TrimSpace(root) != "" {
		if _, err := config.ResolveIsolatedDir(root); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	if rawTimeout, ok := kv[probe.DrawTimeoutSettingKey]; ok {
		sec, err := probe.ValidateDrawTimeoutSec(rawTimeout)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		kv[probe.DrawTimeoutSettingKey] = strconv.Itoa(sec)
	}
	if err := s.store.PutSettings(kv); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, hasMode := kv["proxy_mode"]; hasMode {
		if all, err := s.store.GetSettings(); err == nil {
			s.client.ConfigureProxy(r.Context(), all["proxy_mode"], all["proxy_url"])
		}
	} else if _, hasURL := kv["proxy_url"]; hasURL {
		if all, err := s.store.GetSettings(); err == nil {
			s.client.ConfigureProxy(r.Context(), all["proxy_mode"], all["proxy_url"])
		}
	}
	s.handleGetSettings(w, r)
}

func (s *Server) handleDetectProxy(w http.ResponseWriter, r *http.Request) {
	all, _ := s.store.GetSettings()
	pCfg := s.client.ConfigureProxy(r.Context(), all["proxy_mode"], all["proxy_url"])
	writeJSON(w, http.StatusOK, pCfg)
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RootDir string `json:"rootDir"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	targetRoot := strings.TrimSpace(body.RootDir)
	if targetRoot == "" {
		targetRoot = s.isolatedDir
	}
	isolated, err := config.ResolveIsolatedDir(targetRoot)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	dest, err := s.store.BackupDB(isolated)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dest, "isolatedDir": isolated})
}

func (s *Server) handleListRefModels(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.fpMgr.Models(ctx))
}

func (s *Server) handleSyncFingerprint(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	info, err := s.fpMgr.SyncLibrary(ctx)
	if err != nil {
		s.logger.Error("fingerprint", "同步 Dubias 指纹库失败", map[string]any{"error": err.Error()})
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "library": info})
		return
	}
	s.logger.Info("fingerprint", "Dubias 指纹参考库已同步", map[string]any{"version": info.Version, "models": info.ModelCount})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "library": info})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 200
	if lStr := q.Get("limit"); lStr != "" {
		if n, err := strconv.Atoi(lStr); err == nil && n > 0 {
			limit = n
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries":     s.logger.Query(q.Get("level"), q.Get("category"), q.Get("q"), limit),
		"categories":  s.logger.Categories(),
		"logDir":      s.logger.LogDir(),
		"currentFile": s.logger.CurrentFilePath(),
	})
}

func (s *Server) handleDownloadLogs(w http.ResponseWriter, r *http.Request) {
	p := s.logger.CurrentFilePath()
	if p == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "log file unavailable"})
		return
	}
	if _, err := os.Stat(p); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "今日暂无日志文件"})
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(p)))
	http.ServeFile(w, r, p)
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	trunc := r.URL.Query().Get("file") == "1"
	if err := s.logger.Clear(trunc); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleGetDrawPool(w http.ResponseWriter, r *http.Request) {
	subjects, actions, scenes := probe.DrawPool()
	writeJSON(w, http.StatusOK, map[string]any{
		"subjects": subjects,
		"actions":  actions,
		"scenes":   scenes,
	})
}
