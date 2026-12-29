package probe

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"modellens/internal/provider"
)

const speedPrompt = "请用清晰的中文简要解释 HTTP/2 多路复用相比 HTTP/1.1 队头阻塞的核心改进，控制在 180 至 220 字左右，不要使用列表编号，直接输出连贯段落。"

var ErrEmptySpeedResult = errors.New("未收到有效正文或输出词元计数，无法计算回复速度。")

// SpeedResult captures timing, throughput, cadence sparkline, and fake-stream verdict.
type SpeedResult struct {
	LastCall      provider.CallResult `json:"-"`
	TTFTText      float64             `json:"ttftText"`
	TTFTThink     *float64            `json:"ttftThink"`
	ThinkDur      float64             `json:"thinkDur"`
	OutDur        float64             `json:"outDur"`
	TotalSec      float64             `json:"totalSec"`
	TPS           float64             `json:"tps"`
	StreamSmooth  bool                `json:"streamSmooth"`
	Cadence       []int               `json:"cadence"`
	ReturnedModel string              `json:"returnedModel"`
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// ComputeCadence maps chunk arrival timestamps into 16 normalized bar heights (1..15)
// and detects suspicious "fake streaming" bursts (huge single-bin spikes or long silent gaps).
func ComputeCadence(started time.Time, completed time.Time, chunks []time.Time) ([]int, bool) {
	const bins = 16
	out := make([]int, bins)
	total := completed.Sub(started)
	if total <= 0 || len(chunks) == 0 {
		return out, true
	}

	first := chunks[0]
	span := completed.Sub(first)
	if span <= 0 {
		span = total
	}
	counts := make([]int, bins)
	maxCount := 0
	nonEmpty := 0

	for _, ts := range chunks {
		pos := int(float64(ts.Sub(first)) / float64(span) * float64(bins))
		if pos < 0 {
			pos = 0
		}
		if pos >= bins {
			pos = bins - 1
		}
		counts[pos]++
		if counts[pos] > maxCount {
			maxCount = counts[pos]
		}
	}
	for i := 0; i < bins; i++ {
		if counts[i] > 0 {
			nonEmpty++
		}
	}
	if maxCount == 0 {
		return out, true
	}

	for i := 0; i < bins; i++ {
		h := int(math.Round(float64(counts[i]) / float64(maxCount) * 14))
		if counts[i] > 0 && h < 2 {
			h = 2
		}
		if h == 0 {
			h = 1
		}
		out[i] = h
	}

	// Fake streaming heuristics:
	// - Almost all chunks dumped into <= 2 bins when duration > 0.8s
	// - Or max inter-chunk gap consumes > 65% of total streaming window
	maxGap := time.Duration(0)
	for i := 1; i < len(chunks); i++ {
		g := chunks[i].Sub(chunks[i-1])
		if g > maxGap {
			maxGap = g
		}
	}
	smooth := true
	if span > 800*time.Millisecond && nonEmpty <= 3 {
		smooth = false
	}
	// Long silent TTFT followed by dumping all chunks in a tiny burst window (classic buffered fake stream)
	if len(chunks) >= 2 && total > 900*time.Millisecond && float64(span) < float64(total)*0.18 {
		smooth = false
	}
	if len(chunks) >= 3 && span > 900*time.Millisecond && float64(maxGap) > float64(span)*0.65 {
		smooth = false
	}
	if len(chunks) <= 2 && total > 1200*time.Millisecond {
		smooth = false
	}
	return out, smooth
}

func estimateTokens(text string, reportedOutput int) float64 {
	if reportedOutput > 0 {
		return float64(reportedOutput)
	}
	// Practical approximation for mixed Chinese/ASCII
	runes := utf8.RuneCountInString(text)
	return float64(runes) * 0.72
}

// RunSpeed executes 1 or more streaming speed probe rounds and averages the metrics.
func RunSpeed(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, rounds int, onProgress func(round int, total int, ev provider.StreamEvent)) (SpeedResult, error) {
	if rounds <= 0 {
		rounds = 1
	}
	if rounds > 5 {
		rounds = 5
	}

	var sumTTFT, sumThinkTTFT, sumThinkDur, sumOutDur, sumTotal, sumTPS float64
	var thinkRounds int
	var lastCadence []int
	var lastModel string
	var lastCall provider.CallResult
	smoothAll := true

	for r := 1; r <= rounds; r++ {
		res, err := client.StreamChat(ctx, cfg, provider.ChatRequest{
			Model:     model,
			Prompt:    speedPrompt,
			Effort:    effort,
			MaxTokens: 2048,
			Stream:    true,
		}, func(ev provider.StreamEvent) {
			if onProgress != nil {
				onProgress(r, rounds, ev)
			}
		})
		lastCall = res
		if err != nil && !errors.Is(err, provider.ErrEmptyStream) {
			return SpeedResult{LastCall: res}, err
		}
		hasText := strings.TrimSpace(res.Text) != ""
		if !hasText && res.Usage.OutputTokens <= 0 {
			return SpeedResult{LastCall: res}, ErrEmptySpeedResult
		}
		if res.ReturnedModel != "" && lastModel == "" {
			lastModel = res.ReturnedModel
		}

		ttftText := res.Duration.Seconds()
		if hasText && !res.FirstTextAt.IsZero() {
			ttftText = res.FirstTextAt.Sub(res.StartedAt).Seconds()
		}
		var thinkTTFT float64
		hasThink := !res.FirstThinkAt.IsZero()
		if hasThink {
			thinkTTFT = res.FirstThinkAt.Sub(res.StartedAt).Seconds()
			thinkRounds++
			sumThinkTTFT += thinkTTFT
		}
		thinkDur := 0.0
		if hasThink {
			thinkDur = math.Max(0, ttftText-thinkTTFT)
		}
		outDur := 0.0
		if hasText && !res.FirstTextAt.IsZero() && res.CompletedAt.After(res.FirstTextAt) {
			outDur = res.CompletedAt.Sub(res.FirstTextAt).Seconds()
		}

		toks := estimateTokens(res.Text, res.Usage.OutputTokens-res.Usage.ReasoningTokens)
		rateDuration := outDur
		if !hasText {
			toks = float64(res.Usage.OutputTokens)
		}
		if rateDuration <= 0.01 {
			rateDuration = res.Duration.Seconds()
		}
		tps := toks / math.Max(rateDuration, 0.001)

		cad, smooth := ComputeCadence(res.StartedAt, res.CompletedAt, res.ChunkTimes)
		lastCadence = cad
		if !smooth {
			smoothAll = false
		}

		sumTTFT += ttftText
		sumThinkDur += thinkDur
		sumOutDur += outDur
		sumTotal += res.Duration.Seconds()
		sumTPS += tps
	}

	n := float64(rounds)
	out := SpeedResult{
		LastCall:      lastCall,
		TTFTText:      round2(sumTTFT / n),
		ThinkDur:      round2(sumThinkDur / n),
		OutDur:        round2(sumOutDur / n),
		TotalSec:      round2(sumTotal / n),
		TPS:           round2(sumTPS / n),
		StreamSmooth:  smoothAll,
		Cadence:       lastCadence,
		ReturnedModel: lastModel,
	}
	if thinkRounds > 0 {
		v := round2(sumThinkTTFT / float64(thinkRounds))
		out.TTFTThink = &v
	}
	return out, nil
}
