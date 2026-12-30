package probe

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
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
		hash := sha256.Sum256(clip.wav)
		if seen[hash] {
			t.Fatal("duplicate WAV")
		}
		seen[hash] = true
		total := 0
		for _, count := range clip.groups {
			if count < 1 || count > 3 {
				t.Fatalf("invalid groups: %v", clip.groups)
			}
			total += count
		}
		if total < 4 || total > 7 || clip.longGroup < 1 || clip.longGroup > 3 {
			t.Fatalf("invalid groups %v or longGroup %d", clip.groups, clip.longGroup)
		}
		checkAudioWAV(t, clip)
	}
}

func TestAudioContours(t *testing.T) {
	seen := map[string]bool{}
	for _, contour := range audioContours {
		seen[contour.name] = true
		for longGroup := 1; longGroup <= 3; longGroup++ {
			for _, groups := range [][3]int{{1, 2, 1}, {2, 3, 1}, {3, 1, 3}} {
				checkAudioWAV(t, renderAudio(groups, contour, longGroup))
			}
		}
	}
	if len(seen) != 4 {
		t.Fatalf("expected four contours, got %v", seen)
	}
}

func checkAudioWAV(t *testing.T, clip audioChallenge) {
	t.Helper()
	wav := clip.wav
	order := binary.LittleEndian
	if len(wav) != 80044 || string(wav[:4]) != "RIFF" || string(wav[8:16]) != "WAVEfmt " || string(wav[36:40]) != "data" ||
		order.Uint32(wav[4:]) != 80036 || order.Uint32(wav[16:]) != 16 || order.Uint16(wav[20:]) != 1 || order.Uint16(wav[22:]) != 1 ||
		order.Uint32(wav[24:]) != 8000 || order.Uint32(wav[28:]) != 16000 || order.Uint16(wav[32:]) != 2 || order.Uint16(wav[34:]) != 16 || order.Uint32(wav[40:]) != 80000 {
		t.Fatal("invalid PCM WAV header")
	}
	pitches, ok := map[string][3]float64{
		"rising":  {280, 440, 680},
		"falling": {680, 440, 280},
		"peak":    {280, 680, 280},
		"valley":  {680, 280, 680},
	}[clip.contour]
	if !ok {
		t.Fatalf("unknown contour %q", clip.contour)
	}
	var counts [3]int
	var group, start, previous, crossings int
	lastSound := -1
	checkTone := func() {
		t.Helper()
		counts[group]++
		duration := float64(lastSound-start+1) / 8
		want := 120.0
		if group+1 == clip.longGroup {
			want = 340
		}
		if math.Abs(duration-want) > 1 {
			t.Fatalf("group %d: got %.2f ms, want %.0f ms", group+1, duration, want)
		}
		hz := 1000 * float64(crossings) / duration
		if math.Abs(hz-pitches[group]) > 0.02*pitches[group]+9 {
			t.Fatalf("%s group %d: got %.1f Hz, want ~%.0f Hz", clip.contour, group+1, hz, pitches[group])
		}
	}
	for index := range (len(wav) - 44) / 2 {
		value := int(int16(order.Uint16(wav[44+2*index:])))
		if value == 0 {
			continue
		}
		gap := index - lastSound - 1
		if lastSound < 0 || gap > 100 {
			if lastSound >= 0 {
				checkTone()
				if gap >= 550*8 {
					group++
					if group >= len(counts) {
						t.Fatal("more than three groups")
					}
				} else if gap < 169*8 || gap > 171*8 {
					t.Fatalf("unexpected gap: %d samples", gap)
				}
			}
			start, crossings, previous = index, 0, 0
		}
		if value > 0 && previous < 0 {
			crossings++
		}
		lastSound, previous = index, value
	}
	if lastSound >= 0 {
		checkTone()
	}
	if counts != clip.groups {
		t.Fatalf("detected %v, expected %v", counts, clip.groups)
	}
}

func TestAudioScoring(t *testing.T) {
	for _, example := range []struct {
		reply, status string
		passes        int
	}{
		{`{"groups":[2,3,1],"contour":"peak","longGroup":2}`, "ok", 4},
		{`{"groups":[3,2,1],"contour":"peak","longGroup":2}`, "warn", 3},
		{`{"groups":[2,3,1,1],"contour":"peak","longGroup":2}`, "warn", 3},
		{`{"groups":[2,3,1],"contour":"valley","longGroup":2}`, "warn", 3},
		{`{"groups":[2,3,1],"contour":"peak","longGroup":1}`, "warn", 3},
		{`{"groups":[2,3,1],"contour":"peak","longGroup":"2"}`, "warn", 3},
		{`{"groups":[2,3,1],"contour":"Peak","longGroup":3}`, "bad", 2},
		{`{"groups":[1,2,3],"contour":"rising","longGroup":3}`, "bad", 1},
		{`{"groups":[2,3,1],"contour":"peak"}`, "bad", 1},
		{`{"groups":[2,3,1],"contour":"peak","longGroup":2,"extra":1}`, "bad", 1},
		{`{"groups":[2,3,1],"contour":"peak","longGroup":1,"longGroup":2}`, "bad", 1},
		{`{"groups":[2,3,1],"contour":"peak","longGroup":2} {}`, "bad", 1},
		{`not json`, "bad", 1},
		{`Audio input is not supported`, "bad", 0},
	} {
		test := newAdvanced(t.Context(), nil, provider.ChannelConfig{}, "native_audio", "model", "off")
		test.scoreAudio(audioChallenge{groups: [3]int{2, 3, 1}, contour: "peak", longGroup: 2}, example.reply)
		item := test.finish()
		if item.Status != example.status || passedCount(item.SubChecks) != example.passes || item.Raw != example.reply || item.ScorePct != float64(25*example.passes) {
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
