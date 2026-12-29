package runner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/store"
)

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
