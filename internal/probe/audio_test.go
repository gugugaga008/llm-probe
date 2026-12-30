package probe

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"modellens/internal/provider"
)

func TestSynthAudio(t *testing.T) {
	seen := map[[32]byte]bool{}
	for range 48 {
		clip := synthAudio()
		wav := clip.wav
		hash := sha256.Sum256(wav)
		if seen[hash] || clip.beeps < 2 || clip.beeps > 5 || (clip.trend != "rising" && clip.trend != "falling") {
			t.Fatal("duplicate or invalid challenge")
		}
		seen[hash] = true
		order := binary.LittleEndian
		if len(wav) != 40044 || string(wav[:4]) != "RIFF" || string(wav[8:16]) != "WAVEfmt " || string(wav[36:40]) != "data" ||
			order.Uint32(wav[4:]) != 40036 || order.Uint32(wav[16:]) != 16 || order.Uint16(wav[20:]) != 1 || order.Uint16(wav[22:]) != 1 ||
			order.Uint32(wav[24:]) != 8000 || order.Uint32(wav[28:]) != 16000 || order.Uint16(wav[32:]) != 2 || order.Uint16(wav[34:]) != 16 || order.Uint32(wav[40:]) != 40000 {
			t.Fatal("invalid PCM WAV header")
		}
		var cycles []int
		var lastSound, start, previous, crossings int
		for index := range 20000 {
			value := int(int16(order.Uint16(wav[44+2*index:])))
			if value == 0 {
				continue
			}
			if index-lastSound > 100 {
				if lastSound != 0 {
					if index-lastSound < 2070 || index-lastSound > 2090 || lastSound-start < 1750 || lastSound-start > 1760 {
						t.Fatal("unexpected tone or gap length")
					}
					cycles = append(cycles, crossings)
				}
				start, crossings, previous = index, 0, 0
			}
			if value > 0 && previous < 0 {
				crossings++
			}
			lastSound, previous = index, value
		}
		cycles = append(cycles, crossings)
		if len(cycles) != clip.beeps {
			t.Fatalf("detected %v, expected %d beeps", cycles, clip.beeps)
		}
		for index, value := range cycles {
			if value < 65 || value > 150 || index > 0 && ((clip.trend == "rising" && value <= cycles[index-1]) || (clip.trend == "falling" && value >= cycles[index-1])) {
				t.Fatalf("unexpected %s pitch sequence %v", clip.trend, cycles)
			}
		}
	}
}

func TestAudioScoring(t *testing.T) {
	for _, example := range []struct {
		reply, status string
		passes        int
	}{
		{`{"beeps":4,"trend":"rising"}`, "ok", 3},
		{`{"beeps":4,"trend":"falling"}`, "warn", 2},
		{`{"beeps":3,"trend":"rising"}`, "warn", 2},
		{`{"beeps":3,"trend":"falling"}`, "bad", 1},
		{`{"beeps":4,"trend":"rising","extra":1}`, "bad", 1},
		{`{"beeps":1,"beeps":4,"trend":"rising"}`, "bad", 1},
		{`{"beeps":4,"trend":"rising"} {}`, "bad", 1},
		{`{"beeps":"4","trend":"rising"}`, "warn", 2},
		{`not json`, "bad", 1},
		{`Audio input is not supported`, "bad", 0},
	} {
		test := newAdvanced(t.Context(), nil, provider.ChannelConfig{}, "native_audio", "model", "off")
		test.scoreAudio(audioChallenge{beeps: 4, trend: "rising"}, example.reply)
		item := test.finish()
		if item.Status != example.status || passedCount(item.SubChecks) != example.passes || item.Raw != example.reply {
			t.Errorf("%s: %+v", example.reply, item)
		}
	}
}

func TestAudioProtocolFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(writer, `{"error":"unsupported audio"}`)
	}))
	defer server.Close()
	cfg := provider.ChannelConfig{Proto: provider.ProtoOpenAI, BaseURL: server.URL}
	item := RunNativeAudio(t.Context(), provider.NewClient(), cfg, "alias", "off")
	if item.Status != "bad" || !strings.Contains(item.Summary, "400") || len(item.SubChecks) != 1 || item.SubChecks[0].Passed {
		t.Fatal(item.Summary)
	}
	cfg.Proto = provider.ProtoAnthropic
	item = RunNativeAudio(t.Context(), provider.NewClient(), cfg, "alias", "off")
	if item.Status != "skipped" || !strings.Contains(item.Summary, "Anthropic") || item.AudioDataURI != "" {
		t.Fatal(item.Summary)
	}
}
