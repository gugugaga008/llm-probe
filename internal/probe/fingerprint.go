package probe

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	lmfpd "github.com/Ikaleio/dubias/sdk/go"
	"modellens/internal/logger"
	"modellens/internal/provider"
	"modellens/internal/store"
)

// RefModel describes one model entry inside the loaded Dubias reference bank.
type RefModel struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Family      string `json:"family"`
	FamilyName  string `json:"familyName"`
}

var trailingDigitsRe = regexp.MustCompile(`[0-9]+$`)

func joinNums(nums []int) string {
	var b strings.Builder
	for i, n := range nums {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Itoa(n))
	}
	return b.String()
}

// readRefModelsFromCache reads the embedded bundle.json header directly from lmfpd-data.bin
// (layout: uint32 little-endian bundle length + bundle.json bytes + detector binary).
func readRefModelsFromCache(cachePath string) []RefModel {
	if cachePath == "" {
		return nil
	}
	f, err := os.Open(cachePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	var lenBuf [4]byte
	if _, err := io.ReadFull(f, lenBuf[:]); err != nil {
		return nil
	}
	n := binary.LittleEndian.Uint32(lenBuf[:])
	if n == 0 || n > 16*1024*1024 {
		return nil
	}
	jsonBytes := make([]byte, n)
	if _, err := io.ReadFull(f, jsonBytes); err != nil {
		return nil
	}
	var bundle struct {
		Models []struct {
			ID          string `json:"id"`
			DisplayName string `json:"display_name"`
			Family      string `json:"family"`
			FamilyName  string `json:"family_name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(jsonBytes, &bundle); err != nil || len(bundle.Models) == 0 {
		return nil
	}
	out := make([]RefModel, 0, len(bundle.Models))
	for _, m := range bundle.Models {
		if strings.TrimSpace(m.ID) == "" {
			continue
		}
		out = append(out, RefModel{
			ID:          m.ID,
			DisplayName: m.DisplayName,
			Family:      m.Family,
			FamilyName:  m.FamilyName,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FamilyName != out[j].FamilyName {
			return out[i].FamilyName < out[j].FamilyName
		}
		return out[i].ID < out[j].ID
	})
	return out
}

type LibraryInfo struct {
	ModelCount int    `json:"modelCount"`
	Version    string `json:"version"`
	Source     string `json:"source"`
	Ready      bool   `json:"ready"`
	CachePath  string `json:"cachePath"`
	Error      string `json:"error,omitempty"`
}

// FingerprintManager caches the loaded Dubias Detector and allows on-demand syncing.
type FingerprintManager struct {
	mu        sync.RWMutex
	cachePath string
	detector  *lmfpd.Detector
	models    []RefModel
	modelCnt  int
	lastErr   string
}

func NewFingerprintManager(isolatedDir string) *FingerprintManager {
	return &FingerprintManager{
		cachePath: filepath.Join(isolatedDir, "lmfpd-data.bin"),
	}
}

func (fm *FingerprintManager) SetCacheDir(isolatedDir string) {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	newPath := filepath.Join(isolatedDir, "lmfpd-data.bin")
	if newPath != fm.cachePath {
		fm.cachePath = newPath
	}
}

func (fm *FingerprintManager) Info() LibraryInfo {
	fm.mu.RLock()
	defer fm.mu.RUnlock()
	info := LibraryInfo{
		ModelCount: fm.modelCnt,
		Source:     "lm.ikale.io / jsdmirror",
		CachePath:  fm.cachePath,
		Ready:      fm.detector != nil,
		Error:      fm.lastErr,
	}
	if fm.detector != nil {
		info.Version = fm.detector.BuiltAt()
	}
	return info
}

func (fm *FingerprintManager) EnsureLoaded(ctx context.Context) (*lmfpd.Detector, error) {
	fm.mu.RLock()
	if fm.detector != nil {
		d := fm.detector
		fm.mu.RUnlock()
		return d, nil
	}
	cachePath := fm.cachePath
	fm.mu.RUnlock()

	d, err := lmfpd.Load(ctx, lmfpd.LoadOptions{
		Cache: cachePath,
	})
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if err != nil {
		fm.lastErr = err.Error()
		return nil, err
	}
	fm.detector = d
	if len(fm.models) == 0 {
		if list := readRefModelsFromCache(cachePath); len(list) > 0 {
			fm.models = list
			fm.modelCnt = len(list)
		}
	}
	fm.lastErr = ""
	return d, nil
}

// Models returns the sorted list of models in the loaded Dubias reference bank.
func (fm *FingerprintManager) Models(ctx context.Context) []RefModel {
	if _, err := fm.EnsureLoaded(ctx); err != nil {
		return []RefModel{}
	}
	fm.mu.RLock()
	defer fm.mu.RUnlock()
	out := make([]RefModel, len(fm.models))
	copy(out, fm.models)
	return out
}

// SyncLibrary forces a fresh check/download against Dubias data sources.
func (fm *FingerprintManager) SyncLibrary(ctx context.Context) (LibraryInfo, error) {
	fm.mu.RLock()
	cachePath := fm.cachePath
	fm.mu.RUnlock()

	d, err := lmfpd.Load(ctx, lmfpd.LoadOptions{
		Cache: cachePath,
		TTL:   -1, // force revalidation
	})
	fm.mu.Lock()
	if err != nil {
		fm.lastErr = err.Error()
		info := LibraryInfo{
			ModelCount: fm.modelCnt,
			Source:     "lm.ikale.io / jsdmirror",
			CachePath:  fm.cachePath,
			Ready:      fm.detector != nil,
			Error:      fm.lastErr,
		}
		if fm.detector != nil {
			info.Version = fm.detector.BuiltAt()
		}
		fm.mu.Unlock()
		return info, err
	}
	if d != nil {
		fm.detector = d
		if list := readRefModelsFromCache(cachePath); len(list) > 0 {
			fm.models = list
			fm.modelCnt = len(list)
		}
	}
	fm.lastErr = ""
	info := LibraryInfo{
		ModelCount: fm.modelCnt,
		Source:     "lm.ikale.io / jsdmirror",
		CachePath:  fm.cachePath,
		Ready:      fm.detector != nil,
	}
	if fm.detector != nil {
		info.Version = fm.detector.BuiltAt()
	}
	fm.mu.Unlock()
	return info, nil
}

func (fm *FingerprintManager) setModelCount(n int) {
	if n <= 0 {
		return
	}
	fm.mu.Lock()
	fm.modelCnt = n
	fm.mu.Unlock()
}

// FingerprintResult contains everything needed by the ReportView & CompareView.
type FingerprintResult struct {
	Status        string                       `json:"fpStatus"` // ok | bad | warn | skipped
	Confidence    float64                      `json:"fpConfidence"`
	DeclaredPct   float64                      `json:"fpDeclaredPct"`
	MatchModel    string                       `json:"fpMatchModel"`
	MatchFamily   string                       `json:"fpMatchFamily"`
	Sprite        string                       `json:"fpSprite"`
	Seed          string                       `json:"fpSeed"`
	TokenizerOK   bool                         `json:"tokenizerOk"`
	Verdict       string                       `json:"fpVerdict"`
	Samples       []store.FingerprintSample    `json:"samples"`
	Candidates    []store.FingerprintCandidate `json:"candidates"`
	ReturnedModel string                       `json:"returnedModel"`
}

func (out *FingerprintResult) acceptAnalysis(analysis *lmfpd.Analysis, err error, declaredModel string) bool {
	if err == nil && analysis != nil && len(analysis.Results) > 0 {
		return true
	}
	out.Status = "warn"
	out.Verdict = "有效样本不足，暂无法判定"
	out.MatchModel = declaredModel
	return false
}

func inferSprite(family, modelID string) string {
	s := strings.ToLower(family + " " + modelID)
	switch {
	case strings.Contains(s, "anthropic") || strings.Contains(s, "claude"):
		return "anthropic"
	case strings.Contains(s, "gemini") || strings.Contains(s, "google"):
		return "gemini"
	case strings.Contains(s, "qwen") || strings.Contains(s, "alibaba"):
		return "qwen"
	case strings.Contains(s, "deepseek"):
		return "deepseek"
	default:
		return "openai"
	}
}

func normalizeModelKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	// Strip routing namespace prefixes like "auto/kimi-k3.2-flash" or "openai/gpt-5.4"
	if idx := strings.LastIndex(s, "/"); idx >= 0 && idx < len(s)-1 {
		s = s[idx+1:]
	}
	// Strip common date suffixes like -2026-03-01 or -20260205
	for _, sep := range []string{"-202", "@"} {
		if idx := strings.Index(s, sep); idx > 0 {
			s = s[:idx]
		}
	}
	return s
}

func isFamilyMatch(declaredModel, matchModel, matchFamily string) bool {
	dm := normalizeModelKey(declaredModel)
	mm := normalizeModelKey(matchModel)
	if dm == mm {
		return true
	}
	if strings.HasPrefix(dm, mm) || strings.HasPrefix(mm, dm) {
		return true
	}
	// Check if same primary model name prefix (e.g. gpt-5 vs gpt-5.4 is distinct; gpt-5.4 vs gpt-5.4-preview is close)
	fam := strings.ToLower(matchFamily)
	if strings.Contains(dm, "gpt") && strings.Contains(fam, "gpt") && strings.Split(dm, "-")[0] == strings.Split(mm, "-")[0] {
		return dm == mm
	}
	return false
}

// RunSampleUpdate reports live streaming updates for one of the 1..3 fingerprint samples.
type SampleUpdate struct {
	Index    int    `json:"index"`
	State    string `json:"state"` // queued | waiting | streaming | complete | failed
	Prompt   string `json:"prompt"`
	Text     string `json:"text"`
	Count    int    `json:"count"`
	Expected int    `json:"expected"`
	Error    string `json:"error,omitempty"`
}

// RunFingerprint generates 1..3 Dubias multilingual challenges, runs them directly
// through our 3-protocol streaming provider (with optional low-effort protection),
// streams live SampleUpdate callbacks, and scores them via Dubias Go SDK.
func RunFingerprint(
	ctx context.Context,
	fm *FingerprintManager,
	client *provider.Client,
	cfg provider.ChannelConfig,
	declaredModel string,
	expectedModel string,
	effort string,
	rounds int,
	forceLow bool,
	checkTokenizer bool,
	lg *logger.Logger,
	onSample func(SampleUpdate),
) (FingerprintResult, error) {
	if rounds < 1 {
		rounds = 1
	}
	if rounds > 3 {
		rounds = 3
	}

	targetModel := strings.TrimSpace(expectedModel)
	if targetModel == "" {
		targetModel = declaredModel
	}

	challenges, err := lmfpd.GenerateChallenges(rounds)
	if err != nil {
		return FingerprintResult{}, err
	}
	lg.Info("fingerprint", fmt.Sprintf("开始指纹采样 (%d 轮): %s (期望基准: %s, 思考: %s)", rounds, declaredModel, targetModel, effort), map[string]any{
		"channel":  cfg.Name,
		"model":    declaredModel,
		"expected": targetModel,
		"forceLow": forceLow,
	})

	fpEffort := effort
	if forceLow {
		if cfg.Proto == provider.ProtoAnthropic {
			fpEffort = "off"
		} else {
			fpEffort = "low"
		}
	}

	var mu sync.Mutex
	emit := func(u SampleUpdate) {
		if onSample == nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		onSample(u)
	}

	samples := make([]store.FingerprintSample, rounds)
	outputs := make([]lmfpd.Output, rounds)
	var firstReturnedModel string
	var tokUsageMatches = true
	var tokChecked bool

	// Announce queued state first
	for i, ch := range challenges {
		samples[i] = store.FingerprintSample{
			Index:    i,
			Prompt:   ch.Prompt,
			Expected: ch.ExpectedCount,
		}
		emit(SampleUpdate{
			Index:    i,
			State:    "queued",
			Prompt:   ch.Prompt,
			Expected: ch.ExpectedCount,
		})
	}

	var wg sync.WaitGroup
	for i, ch := range challenges {
		wg.Add(1)
		go func(idx int, chal lmfpd.Challenge) {
			defer wg.Done()
			// Match Dubias SDK: omit max_tokens for OpenAI/Responses so reasoning tokens never starve text output.
			fpMaxTokens := 0
			if cfg.Proto == provider.ProtoAnthropic {
				fpMaxTokens = 8192
			}
			minAccept := int(float64(chal.ExpectedCount) * 0.6)

			var bestText string
			var bestNums int
			var bestModel string
			var lastErr error

			for attempt := 0; attempt < 2; attempt++ {
				if attempt > 0 {
					select {
					case <-time.After(500 * time.Millisecond):
					case <-ctx.Done():
					}
					if ctx.Err() != nil {
						break
					}
				}
				emit(SampleUpdate{
					Index:    idx,
					State:    "waiting",
					Prompt:   chal.Prompt,
					Expected: chal.ExpectedCount,
				})

				var replyBuf strings.Builder
				var lastEmit time.Time
				var cappedText string
				var earlyStopped bool
				sampleCtx, sampleCancel := context.WithCancel(ctx)

				res, err := client.StreamChat(sampleCtx, cfg, provider.ChatRequest{
					Model:     declaredModel,
					Prompt:    chal.Prompt,
					Effort:    fpEffort,
					MaxTokens: fpMaxTokens,
					Stream:    true,
				}, func(ev provider.StreamEvent) {
					if ev.TextDelta == "" || earlyStopped {
						return
					}
					replyBuf.WriteString(ev.TextDelta)
					cur := replyBuf.String()
					// Mirror Dubias SDK: strip trailing incomplete digits before counting during streaming.
					stable := trailingDigitsRe.ReplaceAllString(cur, "")
					nums := lmfpd.ParseNumbers(stable)
					if len(nums) >= chal.ExpectedCount {
						cappedText = joinNums(nums[:chal.ExpectedCount])
						earlyStopped = true
						emit(SampleUpdate{
							Index:    idx,
							State:    "streaming",
							Prompt:   chal.Prompt,
							Text:     cappedText[max(0, len(cappedText)-260):],
							Count:    chal.ExpectedCount,
							Expected: chal.ExpectedCount,
						})
						sampleCancel()
						return
					}
					if time.Since(lastEmit) > 85*time.Millisecond {
						lastEmit = time.Now()
						preview := cur
						if len(preview) > 260 {
							preview = preview[len(preview)-260:]
						}
						emit(SampleUpdate{
							Index:    idx,
							State:    "streaming",
							Prompt:   chal.Prompt,
							Text:     preview,
							Count:    len(nums),
							Expected: chal.ExpectedCount,
						})
					}
				})
				sampleCancel()

				if earlyStopped && ctx.Err() == nil && (err == nil || errors.Is(err, context.Canceled)) {
					bestText = cappedText
					bestNums = chal.ExpectedCount
					if res.ReturnedModel != "" {
						bestModel = res.ReturnedModel
					}
					lastErr = nil
					lg.Info("fingerprint", fmt.Sprintf("样本 %d 已达标早停截断 (%d/%d)", idx+1, chal.ExpectedCount, chal.ExpectedCount), map[string]any{
						"sample": idx + 1,
						"count":  chal.ExpectedCount,
						"model":  declaredModel,
					})
					break
				}

				if err != nil {
					lastErr = err
					lg.Warn("fingerprint", fmt.Sprintf("样本 %d 第 %d 次请求失败: %v", idx+1, attempt+1, err), map[string]any{
						"sample":  idx + 1,
						"attempt": attempt + 1,
						"model":   declaredModel,
					})
					if ctx.Err() != nil {
						break
					}
					continue
				}

				rawNums := lmfpd.ParseNumbers(res.Text)
				finalText := res.Text
				finalCount := len(rawNums)
				if finalCount > chal.ExpectedCount {
					finalText = joinNums(rawNums[:chal.ExpectedCount])
					finalCount = chal.ExpectedCount
				}
				if finalCount >= bestNums || (attempt == 0 && bestText == "") {
					bestText = finalText
					bestNums = finalCount
					if res.ReturnedModel != "" {
						bestModel = res.ReturnedModel
					}
				}
				if finalCount >= minAccept {
					lastErr = nil
					lg.Info("fingerprint", fmt.Sprintf("样本 %d 采集完成 (%d/%d)", idx+1, finalCount, chal.ExpectedCount), map[string]any{
						"sample":   idx + 1,
						"count":    finalCount,
						"rawCount": len(rawNums),
						"expected": chal.ExpectedCount,
					})
					break
				}
				lg.Warn("fingerprint", fmt.Sprintf("样本 %d 数字不足 (%d/%d)，准备重试", idx+1, finalCount, chal.ExpectedCount), map[string]any{
					"sample":   idx + 1,
					"count":    finalCount,
					"expected": chal.ExpectedCount,
					"attempt":  attempt + 1,
				})
			}

			if bestNums == 0 && lastErr != nil && bestText == "" {
				emit(SampleUpdate{
					Index:    idx,
					State:    "failed",
					Prompt:   chal.Prompt,
					Expected: chal.ExpectedCount,
					Error:    lastErr.Error(),
				})
				mu.Lock()
				samples[idx].Reply = "请求失败: " + lastErr.Error()
				outputs[idx] = lmfpd.Output{Text: "", ExpectedCount: chal.ExpectedCount}
				mu.Unlock()
				return
			}

			mu.Lock()
			if firstReturnedModel == "" && bestModel != "" {
				firstReturnedModel = bestModel
			}
			samples[idx] = store.FingerprintSample{
				Index:    idx,
				Prompt:   chal.Prompt,
				Reply:    bestText,
				Count:    bestNums,
				Expected: chal.ExpectedCount,
			}
			outputs[idx] = lmfpd.Output{
				Text:          bestText,
				ExpectedCount: chal.ExpectedCount,
			}
			mu.Unlock()

			emit(SampleUpdate{
				Index:    idx,
				State:    "complete",
				Prompt:   chal.Prompt,
				Text:     bestText,
				Count:    bestNums,
				Expected: chal.ExpectedCount,
			})
		}(i, ch)
	}
	wg.Wait()

	// Optional lightweight tokenizer sanity check via returned prompt_tokens on a fixed probe string
	if checkTokenizer {
		const probeText = "ModelLens tokenizer verification: 1234567890 αβγδ 你好世界こんにちは"
		tRes, tErr := client.StreamChat(ctx, cfg, provider.ChatRequest{
			Model:     declaredModel,
			Prompt:    probeText,
			Effort:    "off",
			MaxTokens: 4,
			Stream:    false,
		}, nil)
		if tErr == nil && tRes.Usage.InputTokens > 0 {
			tokChecked = true
			// Expect reasonable token count for this ~65 char mixed string (typically 12..60 across modern tokenizers)
			if tRes.Usage.InputTokens < 8 || tRes.Usage.InputTokens > 90 {
				tokUsageMatches = false
			}
		}
	}

	out := FingerprintResult{
		Status:        "warn",
		Seed:          fmt.Sprintf("%s-%s-%d", cfg.ID, targetModel, time.Now().UnixNano()),
		Sprite:        inferSprite("", targetModel),
		TokenizerOK:   !tokChecked || tokUsageMatches,
		Samples:       samples,
		Candidates:    []store.FingerprintCandidate{},
		ReturnedModel: firstReturnedModel,
	}

	detector, err := fm.EnsureLoaded(ctx)
	if err != nil {
		out.Status = "warn"
		out.Verdict = "指纹库未就绪"
		out.MatchModel = declaredModel
		out.MatchFamily = "离线未评分"
		return out, nil
	}

	analysis, err := detector.Analyze(outputs, false)
	if !out.acceptAnalysis(analysis, err, declaredModel) {
		return out, nil
	}

	fm.setModelCount(len(analysis.Results))
	fm.mu.Lock()
	if len(fm.models) == 0 {
		list := make([]RefModel, 0, len(analysis.Results))
		for _, result := range analysis.Results {
			list = append(list, RefModel{
				ID:          result.Model,
				DisplayName: result.DisplayName,
				Family:      result.Family,
				FamilyName:  result.FamilyName,
			})
		}
		sort.Slice(list, func(left, right int) bool {
			if list[left].FamilyName != list[right].FamilyName {
				return list[left].FamilyName < list[right].FamilyName
			}
			return list[left].ID < list[right].ID
		})
		fm.models = list
	}
	fm.mu.Unlock()

	for _, r := range analysis.Results {
		pct := 0.0
		if r.Probability != nil {
			pct = math.Round(*r.Probability*1000) / 10
		} else if analysis.Decision == "partial" {
			// When fewer than 3 valid samples exist, present relative normalized score indicator as 0 until calibrated
			pct = 0
		}
		out.Candidates = append(out.Candidates, store.FingerprintCandidate{
			Name:   r.Model,
			Family: r.FamilyName,
			Pct:    pct,
		})
	}

	top := out.Candidates[0]
	out.MatchModel = top.Name
	out.MatchFamily = top.Family
	out.Sprite = inferSprite(top.Family, top.Name)
	out.Confidence = top.Pct

	// Lookup probability assigned to expected/declared model
	targetKey := normalizeModelKey(targetModel)
	for _, c := range out.Candidates {
		ck := normalizeModelKey(c.Name)
		if ck == targetKey || strings.HasPrefix(targetKey, ck) || strings.HasPrefix(ck, targetKey) {
			if c.Pct > out.DeclaredPct {
				out.DeclaredPct = c.Pct
			}
		}
	}

	if analysis.Decision == "partial" {
		out.Status = "warn"
		out.Verdict = fmt.Sprintf("部分样本排行 (%d/3) · 需 3 轮有效样本校准置信度", analysis.UsedOutputs)
		lg.Warn("fingerprint", fmt.Sprintf("指纹部分样本排行: top=%s (%d/3)", top.Name, analysis.UsedOutputs), map[string]any{
			"top":      top.Name,
			"expected": targetModel,
			"used":     analysis.UsedOutputs,
		})
		return out, nil
	}

	matched := isFamilyMatch(targetModel, top.Name, top.Family)
	if matched || out.DeclaredPct >= 50 {
		out.Status = "ok"
		out.Verdict = "与宣称一致"
		if out.DeclaredPct == 0 {
			out.DeclaredPct = top.Pct
		}
	} else {
		out.Status = "bad"
		out.Verdict = "模型不匹配"
	}
	lg.Info("fingerprint", fmt.Sprintf("指纹判定完成: %s · top=%s %.1f%% (期望 %s %.1f%%)", out.Verdict, top.Name, top.Pct, targetModel, out.DeclaredPct), map[string]any{
		"verdict":     out.Verdict,
		"top":         top.Name,
		"confidence":  top.Pct,
		"expected":    targetModel,
		"declaredPct": out.DeclaredPct,
	})
	return out, nil
}
