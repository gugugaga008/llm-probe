package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/store"
)

func TestAstraUnifiedAudit(t *testing.T) {
	const gateway = "com-magpie/f-api-2/group/gpt-6.3-astra"
	var calls atomic.Int32
	var audio atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		var body struct {
			Model    string
			Tools    json.RawMessage
			Messages []struct{ Content json.RawMessage }
		}
		if json.NewDecoder(request.Body).Decode(&body) != nil || body.Model != gateway || len(body.Messages) != 1 || body.Tools != nil {
			t.Error("unexpected request")
			return
		}
		content := body.Messages[0].Content
		var prompt string
		if json.Unmarshal(content, &prompt) == nil {
			if !strings.Contains(prompt, "严格离线") || !strings.Contains(prompt, "Q5 [2026-11]") || !strings.Contains(prompt, "Q4 [2026-05]") {
				t.Error(prompt)
			}
		} else {
			var parts []struct {
				Audio struct{ Data string } `json:"input_audio"`
			}
			if json.Unmarshal(content, &parts) != nil || len(parts) != 2 || len(parts[1].Audio.Data) < 53000 {
				t.Error("missing audio")
				return
			}
			audio.Store(parts[1].Audio.Data)
		}
		fmt.Fprint(writer, `{"choices":[{"message":{"content":"{}"}}],"usage":{"prompt_tokens":10,"completion_tokens":3}}`)
	}))
	defer server.Close()
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	channel, err := database.CreateChannel(store.Channel{Name: "test", BaseURL: server.URL, Proto: provider.ProtoOpenAI})
	if err != nil {
		t.Fatal(err)
	}
	runner := New(database, provider.NewClient(), nil, nil)
	health := false
	req := AuditRequest{ChannelID: channel.ID, Model: gateway, PelicanMode: "off", CheckHealth: &health}
	keys := []string{"knowledge_cutoff", "native_audio"}
	for _, key := range keys {
		req.AdvancedTests = []string{key}
		for _, target := range []string{"", "__other__", "gpt-6.2-astra", "gemini-helium", "claude-opus-5-6", "deepseek", gateway} {
			req.ExpectedModel = target
			if _, err := runner.Start(req); err == nil {
				t.Fatalf("accepted %s for %q", key, target)
			}
		}
		if _, err := runner.StartAdvanced(AdvancedRequest{ChannelID: channel.ID, Model: probe.AstraModel, Tests: req.AdvancedTests}); err == nil {
			t.Fatal("legacy request lacks target")
		}
	}
	req.ExpectedModel, req.AdvancedTests = probe.AstraModel, keys
	runID, err := runner.Start(req)
	if err != nil {
		t.Fatal(err)
	}
	stream, events, done, found := runner.Subscribe(runID)
	if !found {
		t.Fatal("run disappeared")
	}
	deadline := time.After(5 * time.Second)
	for !done {
		select {
		case event, open := <-stream:
			if open {
				events = append(events, event)
			} else {
				done = true
			}
		case <-deadline:
			t.Fatal("audit timed out")
		}
	}
	var emitted []string
	for _, event := range events {
		if event.Type == "adv_item_done" {
			emitted = append(emitted, event.Payload.(store.AdvancedTestItem).Key)
		}
	}
	if !slices.Equal(emitted, keys) || calls.Load() != 2 || events[len(events)-1].Type != "completed" {
		t.Fatalf("calls=%d items=%v", calls.Load(), emitted)
	}
	records, err := database.ListRecords(1)
	if err != nil || len(records) != 1 {
		t.Fatalf("records=%d err=%v", len(records), err)
	}
	record := records[0]
	if record.TotalInputTokens != 20 || record.TotalOutputTokens != 6 || record.ExpectedModel != probe.AstraModel || len(record.AdvancedTests) != 2 || len(record.AdvancedTests[0].SubChecks) != 5 || record.AdvancedTests[1].AudioDataURI != "data:audio/wav;base64,"+audio.Load().(string) {
		t.Fatal("unified record lost usage, target, timeline or audio")
	}
}

func TestTokenizerProgressBeforeCompletion(t *testing.T) {
	database, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var calls atomic.Int32
	release := make(chan struct{}, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if calls.Add(1) == 7 {
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		fmt.Fprint(writer, `{"usage":{"prompt_tokens":10}}`)
	}))
	defer server.Close()
	runner := New(database, provider.NewClient(), nil, nil)
	active := &activeRun{id: "test", cancel: cancel}
	events, _, _ := active.subscribe()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}
	go runner.executeAdvanced(ctx, active, cfg, store.AdvancedRun{ID: active.id, Model: "test", SelectedTests: []string{"tokenizer"}})
	steps := 0
	for event := range events {
		switch event.Type {
		case "adv_stage":
			payload := event.Payload.(map[string]string)
			if payload["stage"] != "tokenizer" {
				continue
			}
			steps++
			if payload["message"] != fmt.Sprintf("词表精准核验 · 已完成 %d/7 组特征文本…", steps) || payload["label"] == "" {
				t.Fatalf("unexpected progress: %v", payload)
			}
			if steps == 6 {
				release <- struct{}{}
			}
		case "adv_completed":
			if steps != 7 {
				t.Fatalf("got %d progress events", steps)
			}
			return
		}
	}
	t.Fatalf("run terminated after %d progress events without adv_completed", steps)
}

func TestLateDrawCanOnlyAddUsage(t *testing.T) {
	for _, kind := range []string{"2d", "3d"} {
		t.Run(kind, func(t *testing.T) {
			database, err := store.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			record, err := database.SaveRecord(store.Record{ID: "record", TotalInputTokens: 10})
			if err != nil {
				t.Fatal(err)
			}
			runner := New(database, nil, nil, nil)
			run := &activeRun{id: "run"}
			key := drawKey{record.ID, kind}
			other := drawKey{record.ID, "3d"}
			if kind == "3d" {
				other.kind = "2d"
			}
			original := runner.beginDrawLocked(t.Context(), key, run)
			independent := runner.beginDrawLocked(t.Context(), other, run)
			runner.emitDraw(original, "pelican_progress", probe.PelicanProgress{Kind: kind})
			retry := runner.beginDrawLocked(t.Context(), key, nil)
			if original.ctx.Err() == nil || independent.ctx.Err() != nil {
				t.Fatal("wrong attempt cancelled")
			}
			if _, err := runner.finishDraw(retry, drawResult{content: "winner", usage: provider.Usage{InputTokens: 5, OutputTokens: 4, CachedTokens: 2}}); err != nil {
				t.Fatal(err)
			}
			runner.emitDraw(original, "pelican_progress", probe.PelicanProgress{Kind: kind, Preview: "late"})
			_, err = runner.finishDraw(original, drawResult{message: "timeout", usage: provider.Usage{InputTokens: 7, OutputTokens: 3, CachedTokens: 1}})
			if !errors.Is(err, ErrDrawSuperseded) {
				t.Fatalf("late result: %v", err)
			}
			independent.cancel()
			_, err = runner.finishDraw(independent, drawResult{message: "cancelled", usage: provider.Usage{InputTokens: 2, OutputTokens: 1, CachedTokens: 1}})
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel: %v", err)
			}
			saved, err := database.GetRecord(record.ID)
			if err != nil || saved == nil || saved.Pelican2DSVG+saved.Pelican3DHTML != "winner" || saved.Pelican2DError+saved.Pelican3DError != "" || saved.TotalInputTokens != 24 || saved.TotalOutputTokens != 8 || saved.TotalCachedTokens != 4 {
				t.Fatalf("saved=%+v err=%v", saved, err)
			}
			if len(runner.draws) != 0 || len(run.events) != 1 || run.events[0].Type != "pelican_update" {
				t.Fatalf("attempts=%v events=%v", runner.draws, run.events)
			}
		})
	}
}

func TestSlowSubscriberGetsLifecycleAndBoundedProgress(t *testing.T) {
	for _, terminal := range []string{"completed", "cancelled", "error"} {
		run := &activeRun{id: "run"}
		channel, _, _ := run.subscribe()
		for index := range 1000 {
			for _, kind := range []string{"2d", "3d"} {
				run.emit("pelican_progress", probe.PelicanProgress{Kind: kind, TextChars: index})
			}
		}
		if len(channel) > 2 || len(run.events) != 2 || run.events[0].Payload.(probe.PelicanProgress).TextChars != 999 {
			t.Fatalf("queued=%d backlog=%v", len(channel), run.events)
		}
		for index := range 200 {
			run.emit("sample", index)
		}
		for range 6 {
			run.emit("adv_item_start", nil)
			run.emit("adv_item_done", nil)
		}
		want := []string{"core_ready", "pelican_update", "pelican_update", terminal}
		for _, eventType := range want {
			run.emit(eventType, nil)
		}
		var got []string
		for event := range channel {
			if event.Type != "pelican_progress" && event.Type != "sample" {
				got = append(got, event.Type)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestCancelFinishedRun(t *testing.T) {
	for _, terminal := range []string{"completed", "adv_completed", "cancelled", "error"} {
		t.Run(terminal, func(t *testing.T) {
			runner := New(nil, nil, nil, nil)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			run := &activeRun{id: "test", cancel: cancel}
			runner.runs[run.id] = run
			run.emit(terminal, nil)
			if runner.Cancel(run.id) || ctx.Err() != nil {
				t.Fatal("Cancel must leave a finished run alone and return false")
			}
		})
	}
}

func TestUnsubscribeAndExpire(t *testing.T) {
	runner := New(nil, nil, nil, nil)
	run := &activeRun{id: "run"}
	runner.runs[run.id] = run
	channel, _, _, _ := runner.Subscribe(run.id)
	runner.Unsubscribe(run.id, channel)
	runner.Unsubscribe(run.id, channel)
	if len(run.subs) != 0 {
		t.Fatal("disconnected subscriber retained")
	}
	run.emit("completed", nil)
	runner.expireAfter(run, time.Millisecond)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, _, _, found := runner.Subscribe(run.id); !found {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("completed run not expired")
}

func TestAuditEmitsOrderedStagesAndProtocolHealth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"model\":\"test\",\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"chat-1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":1,\"total_tokens\":3}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	channel, err := st.CreateChannel(store.Channel{Name: "test", Proto: provider.ProtoOpenAI, BaseURL: server.URL, Models: []string{"test"}})
	if err != nil {
		t.Fatal(err)
	}
	log, err := logger.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	runner := New(st, provider.NewClient(), nil, log)
	runID, err := runner.Start(AuditRequest{ChannelID: channel.ID, Model: "test", Effort: "low", PelicanMode: "off", FPRounds: 0})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(3 * time.Second)
	var types []string
	for {
		ch, backlog, done, found := runner.Subscribe(runID)
		if !found {
			t.Fatal("run disappeared")
		}
		for _, event := range backlog {
			types = append(types, event.Type)
		}
		if done {
			break
		}
		select {
		case <-deadline:
			t.Fatalf("timeout: %v", types)
		case event, open := <-ch:
			if open {
				types = append(types, event.Type)
			} else {
				goto complete
			}
		}
	}
complete:
	stageOrder := []string{}
	for _, eventType := range types {
		if eventType == "stage" {
			stageOrder = append(stageOrder, eventType)
		}
	}
	if len(stageOrder) < 3 || types[0] != "stage" {
		t.Fatalf("events=%v", types)
	}
	seenHealth := false
	for _, eventType := range types {
		if eventType == "health_item" {
			seenHealth = true
		}
	}
	if !seenHealth {
		t.Fatalf("missing health event: %v", types)
	}
}
