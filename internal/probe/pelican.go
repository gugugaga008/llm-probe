package probe

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"modellens/internal/provider"
)

const (
	DrawModeRandom  = "random"
	DrawModePelican = "pelican"

	DrawTimeoutSettingKey = "draw_timeout_sec"
	DefaultDrawTimeoutSec = 600
	MinDrawTimeoutSec     = 60
	MaxDrawTimeoutSec     = 3600

	classicPelicanTitle = "鹈鹕骑自行车"
	pelican2DPrompt     = "Generate a clean, well-proportioned SVG of a pelican riding a bicycle. Include two spoked wheels, frame, handlebars, pedals, pelican body, wings, curved neck, head, eye, and iconic beak pouch. Output ONLY valid <svg>...</svg> code with no markdown explanation."
	pelican3DPrompt     = "Create a single self-contained HTML file containing an interactive 3D scene (pure HTML5 Canvas 3D projection or inline CSS/Canvas — no external CDN URLs required) of a pelican riding a bicycle that smoothly rotates and allows mouse drag to orbit 360 degrees. Output ONLY the complete HTML code."
)

var (
	drawSubjects = []string{
		"小狐狸", "浣熊", "柴犬", "企鹅", "水豚", "黑猫",
		"小熊猫", "猫头鹰", "柯基", "树懒", "水獭", "白鹅",
		"刺猬", "羊驼", "松鼠", "折耳猫", "仓鼠", "海豹",
		"鸭嘴兽", "鹈鹕", "火烈鸟", "梅花鹿", "北极熊", "小青蛙",
	}
	drawActions = []string{
		"骑恐龙", "乘热气球", "划独木舟", "踩滑板车", "驾驶蒸汽小火车", "骑复古自行车",
		"开敞篷老爷车", "撑油纸伞泛舟", "泡温泉看书", "荡秋千", "骑飞天扫帚", "划帆船",
		"坐纸飞机滑翔", "坐摩天轮", "拉小提琴", "举着纸风车奔跑", "骑滑翔翼", "踩冲浪板",
	}
	drawScenes = []string{
		"晨雾山谷", "日出湖面", "樱花溪流", "霓虹雨夜", "雪落竹林", "星海云端",
		"秋日银杏大道", "荷塘月色", "日落海滨公路", "萤火虫夏夜森林", "彩虹瀑布", "极光冰原",
		"热气球峡谷", "灯笼古镇", "向日葵花田", "云端风车丘陵", "夜市天台", "清晨露营草地",
	}
)

// DrawPool returns defensive copies of the combinatorial drawing subject, action, and scene pools.
func DrawPool() (subjects, actions, scenes []string) {
	subjects = append([]string(nil), drawSubjects...)
	actions = append([]string(nil), drawActions...)
	scenes = append([]string(nil), drawScenes...)
	return subjects, actions, scenes
}

// DrawPromptSpec describes the rolled prompt theme and instructions for 2D/3D generation.
type DrawPromptSpec struct {
	Mode     string `json:"mode"` // "random" | "pelican"
	Title    string `json:"title"`
	Prompt2D string `json:"prompt2d"`
	Prompt3D string `json:"prompt3d"`
}

func randIndex(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return int(time.Now().UnixNano() % int64(n))
	}
	return int(v.Int64())
}

// BuildDrawPrompts creates animated 2D SVG and interactive 3D HTML prompts for a given title.
func BuildDrawPrompts(mode, title string) DrawPromptSpec {
	if mode != DrawModePelican {
		mode = DrawModeRandom
	}
	t := strings.TrimSpace(title)
	if t == "" {
		if mode == DrawModePelican {
			return DrawPromptSpec{
				Mode:     DrawModePelican,
				Title:    classicPelicanTitle,
				Prompt2D: pelican2DPrompt,
				Prompt3D: pelican3DPrompt,
			}
		}
		return RollDrawPrompt(DrawModeRandom)
	}
	if mode == DrawModePelican && t == classicPelicanTitle {
		return DrawPromptSpec{
			Mode:     DrawModePelican,
			Title:    classicPelicanTitle,
			Prompt2D: pelican2DPrompt,
			Prompt3D: pelican3DPrompt,
		}
	}

	p2d := fmt.Sprintf(
		"请创作一幅精致、有层次感、配色和谐的插画级**动态 SVG**，主题是：「%s」。\n"+
			"要求：\n"+
			"1. 使用 `<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 800 500\">`，包含远景、中景、主体角色细节、光影渐变（`<defs>` linearGradient/radialGradient）以及前景点缀。\n"+
			"2. 加入优雅轻柔的循环动画（仅使用 SVG 内置 `<style>` `@keyframes` 或 `<animate>` / `<animateTransform>`，例如云雾缓飘、主体轻微起伏、水面波纹、风车或车轮转动、萤火虫闪烁）。\n"+
			"3. 严禁包含 `<script>`、`<foreignObject>`、事件属性（`onclick` 等）或任何外部图片/字体 URL。\n"+
			"4. 仅输出完整的 `<svg>...</svg>` 代码，不要输出解释文字或 markdown 说明。",
		t,
	)
	p3d := fmt.Sprintf(
		"请创建一个完全自包含的单文件 HTML，使用纯 HTML5 Canvas 3D 投影（或内联 CSS 3D，禁止引用任何外部 CDN 或图片）渲染一个可交互旋转的 3D 场景，主题是：「%s」。\n"+
			"要求：画面精致、配色柔和有层次，自动缓缓旋转并支持鼠标拖拽 360° 观察。仅输出完整的 HTML 代码，不要解释文字。",
		t,
	)
	return DrawPromptSpec{
		Mode:     mode,
		Title:    t,
		Prompt2D: p2d,
		Prompt3D: p3d,
	}
}

// RollDrawPrompt generates a fresh combinatorial prompt (24 × 18 × 18 = 7,776 unique scenes)
// to prevent relay caching and memorization, or returns the classic Pelican prompt.
func RollDrawPrompt(mode string) DrawPromptSpec {
	if strings.ToLower(strings.TrimSpace(mode)) == DrawModePelican {
		return BuildDrawPrompts(DrawModePelican, classicPelicanTitle)
	}
	sub := drawSubjects[randIndex(len(drawSubjects))]
	act := drawActions[randIndex(len(drawActions))]
	scn := drawScenes[randIndex(len(drawScenes))]
	title := fmt.Sprintf("%s%s，%s", sub, act, scn)
	return BuildDrawPrompts(DrawModeRandom, title)
}

var (
	svgBlockRe    = regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg>`)
	svgOpenTagRe  = regexp.MustCompile(`(?is)^<svg\b([^>]*)>`)
	svgRootAttrRe = regexp.MustCompile(`(?is)(?:^|[\s"'])(width|height|viewBox|preserveAspectRatio)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	scriptTagRe   = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	foreignObjRe  = regexp.MustCompile(`(?is)<foreignObject\b[^>]*>.*?</foreignObject>`)
	eventAttrRe   = regexp.MustCompile(`(?is)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	jsHrefRe      = regexp.MustCompile(`(?is)(?:href|xlink:href)\s*=\s*(?:"\s*javascript:[^"]*"|'\s*javascript:[^']*')`)
	extHrefRe     = regexp.MustCompile(`(?is)\s+(?:href|xlink:href)\s*=\s*(?:"\s*https?:[^"]*"|'\s*https?:[^']*')`)
	extCSSURLRe   = regexp.MustCompile(`(?is)url\(\s*["']?https?:[^)]*\)`)
	vectorElemRe  = regexp.MustCompile(`(?i)<(?:path|circle|ellipse|rect|line|polyline|polygon)\b`)
	htmlFenceRe   = regexp.MustCompile("(?is)```html\\s*(.*?)```")
	anyFenceRe    = regexp.MustCompile("(?is)```[a-z]*\\s*(.*?)```")
	htmlDocRe     = regexp.MustCompile(`(?is)(<!DOCTYPE html.*</html>|<html\b.*</html>)`)
)

func parsePositiveSVGNumber(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if strings.HasSuffix(strings.ToLower(s), "px") {
		s = strings.TrimSpace(s[:len(s)-2])
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return "", false
	}
	return strconv.FormatFloat(v, 'f', -1, 64), true
}

func isValidViewBox(raw string) bool {
	fields := strings.FieldsFunc(strings.TrimSpace(raw), func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	if len(fields) != 4 {
		return false
	}
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
		if i >= 2 && v <= 0 {
			return false
		}
	}
	return true
}

func normalizeRootSVGTag(svg string) string {
	loc := svgOpenTagRe.FindStringSubmatchIndex(svg)
	if len(loc) < 4 {
		return svg
	}
	attrs := svg[loc[2]:loc[3]]
	matches := svgRootAttrRe.FindAllStringSubmatchIndex(attrs, -1)

	var rawWidth, rawHeight, rawViewBox string
	type span struct{ start, end int }
	var stripSpans []span

	for _, m := range matches {
		name := strings.ToLower(attrs[m[2]:m[3]])
		var val string
		switch {
		case m[4] >= 0:
			val = attrs[m[4]:m[5]]
		case m[6] >= 0:
			val = attrs[m[6]:m[7]]
		case m[8] >= 0:
			val = attrs[m[8]:m[9]]
		}
		switch name {
		case "width":
			rawWidth = val
			stripSpans = append(stripSpans, span{m[2], m[1]})
		case "height":
			rawHeight = val
			stripSpans = append(stripSpans, span{m[2], m[1]})
		case "preserveaspectratio":
			stripSpans = append(stripSpans, span{m[2], m[1]})
		case "viewbox":
			rawViewBox = strings.TrimSpace(val)
			stripSpans = append(stripSpans, span{m[2], m[1]})
		}
	}

	var kept []string
	cursor := 0
	for _, sp := range stripSpans {
		if chunk := strings.TrimSpace(attrs[cursor:sp.start]); chunk != "" {
			kept = append(kept, chunk)
		}
		cursor = sp.end
	}
	if chunk := strings.TrimSpace(attrs[cursor:]); chunk != "" {
		kept = append(kept, chunk)
	}

	viewBox := rawViewBox
	if !isValidViewBox(viewBox) {
		if w, okW := parsePositiveSVGNumber(rawWidth); okW {
			if h, okH := parsePositiveSVGNumber(rawHeight); okH {
				viewBox = fmt.Sprintf("0 0 %s %s", w, h)
			}
		}
		if !isValidViewBox(viewBox) {
			viewBox = "0 0 800 500"
		}
	}

	parts := []string{"<svg"}
	parts = append(parts, kept...)
	parts = append(parts, fmt.Sprintf(`viewBox="%s"`, viewBox))
	parts = append(parts, `preserveAspectRatio="xMidYMid meet"`)
	return strings.Join(parts, " ") + ">" + svg[loc[1]:]
}

// ExtractAndSanitizeSVG pulls the first <svg>...</svg> block out of a model reply,
// normalizes the root <svg> tag (guaranteeing viewBox and preserveAspectRatio while stripping
// fixed root width/height), preserves safe <style>/@keyframes and SMIL <animate*> animations,
// strips active scripts, event handlers, foreignObjects, and external URLs, and returns
// clean SVG + vector node count.
func ExtractAndSanitizeSVG(raw string) (string, int) {
	m := svgBlockRe.FindString(raw)
	if m == "" {
		return "", 0
	}
	clean := scriptTagRe.ReplaceAllString(m, "")
	clean = foreignObjRe.ReplaceAllString(clean, "")
	clean = eventAttrRe.ReplaceAllString(clean, "")
	clean = jsHrefRe.ReplaceAllString(clean, "")
	clean = extHrefRe.ReplaceAllString(clean, "")
	clean = extCSSURLRe.ReplaceAllString(clean, "none")
	clean = normalizeRootSVGTag(strings.TrimSpace(clean))
	nodes := len(vectorElemRe.FindAllString(clean, -1))
	return strings.TrimSpace(clean), nodes
}

// Extract3DHTML pulls a self-contained HTML snippet from a model reply.
func Extract3DHTML(raw string) string {
	if m := htmlFenceRe.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	if m := htmlDocRe.FindString(raw); m != "" {
		return strings.TrimSpace(m)
	}
	if m := anyFenceRe.FindStringSubmatch(raw); len(m) > 1 {
		if strings.Contains(strings.ToLower(m[1]), "<canvas") || strings.Contains(strings.ToLower(m[1]), "<html") {
			return strings.TrimSpace(m[1])
		}
	}
	if strings.Contains(strings.ToLower(raw), "<svg") {
		if svg, _ := ExtractAndSanitizeSVG(raw); svg != "" {
			return `<!DOCTYPE html><html><body style="margin:0;display:grid;place-items:center;height:100vh;background:transparent;">` + svg + `</body></html>`
		}
	}
	return ""
}

// PelicanResult stores 2D SVG and/or 3D HTML drawing generation results.
type PelicanResult struct {
	SVG2D   string  `json:"pelican2dSvg"`
	Time2D  float64 `json:"pelican2dTime"`
	Nodes2D int     `json:"pelican2dNodes"`
	HTML3D  string  `json:"pelican3dHtml"`
	Time3D  float64 `json:"pelican3dTime"`
}

// ResolveDrawTimeoutSec parses a stored drawing timeout (seconds), defaulting to
// DefaultDrawTimeoutSec (600s / 10m) when unset or invalid, and clamping to [60, 3600].
func ResolveDrawTimeoutSec(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return DefaultDrawTimeoutSec
	}
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return DefaultDrawTimeoutSec
	}
	if v < MinDrawTimeoutSec {
		return MinDrawTimeoutSec
	}
	if v > MaxDrawTimeoutSec {
		return MaxDrawTimeoutSec
	}
	return v
}

// ValidateDrawTimeoutSec strictly validates user-supplied drawing timeout values (in seconds).
func ValidateDrawTimeoutSec(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("绘图超时时间不能为空")
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, errors.New("绘图超时时间必须为整数（单位：秒）")
	}
	if v < MinDrawTimeoutSec || v > MaxDrawTimeoutSec {
		return 0, fmt.Errorf("绘图超时时间需在 %d~%d 秒（%d~%d 分钟）之间", MinDrawTimeoutSec, MaxDrawTimeoutSec, MinDrawTimeoutSec/60, MaxDrawTimeoutSec/60)
	}
	return v, nil
}

func resolvePelicanConfig(cfg provider.ChannelConfig, timeoutSec int) provider.ChannelConfig {
	pCfg := cfg
	if timeoutSec <= 0 {
		timeoutSec = DefaultDrawTimeoutSec
	} else if timeoutSec < MinDrawTimeoutSec {
		timeoutSec = MinDrawTimeoutSec
	} else if timeoutSec > MaxDrawTimeoutSec {
		timeoutSec = MaxDrawTimeoutSec
	}
	// Drawing requests always use the resolved drawing timeout even when the channel default is smaller (e.g., 60s).
	pCfg.TimeoutSec = timeoutSec
	return pCfg
}

type PelicanProgress struct {
	Kind       string  `json:"kind"`
	HTTPStatus int     `json:"httpStatus"`
	TextChars  int     `json:"textChars"`
	ThinkChars int     `json:"thinkChars"`
	ElapsedSec float64 `json:"elapsedSec"`
	IdleSec    float64 `json:"idleSec"`
	Preview    string  `json:"preview"`
}

type drawingError struct {
	message string
	cause   error
}

func (failure drawingError) Error() string { return failure.message }
func (failure drawingError) Unwrap() error { return failure.cause }

func streamDrawing(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, timeoutSec int, kind, prompt string, onProgress func(PelicanProgress)) (provider.CallResult, float64, error) {
	pCfg := resolvePelicanConfig(cfg, timeoutSec)
	maxTokens := 0
	if pCfg.Proto == provider.ProtoAnthropic {
		maxTokens = 16384
	}
	start := time.Now()
	lastOutput := start
	progress := PelicanProgress{Kind: kind}
	var lock sync.Mutex
	var preview []rune
	snapshot := func() PelicanProgress {
		lock.Lock()
		defer lock.Unlock()
		progress.ElapsedSec = round2(time.Since(start).Seconds())
		progress.IdleSec = round2(time.Since(lastOutput).Seconds())
		progress.Preview = string(preview)
		return progress
	}
	finished := make(chan struct{})
	var reporter sync.WaitGroup
	if onProgress != nil {
		reporter.Go(func() {
			ticker := time.NewTicker(500 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-finished:
					return
				case <-ticker.C:
					onProgress(snapshot())
				}
			}
		})
	}
	res, err := client.StreamChat(ctx, pCfg, provider.ChatRequest{
		Model:     model,
		Prompt:    prompt,
		Effort:    effort,
		MaxTokens: maxTokens,
		Stream:    true,
	}, func(event provider.StreamEvent) {
		lock.Lock()
		defer lock.Unlock()
		progress.HTTPStatus = event.StatusCode
		if event.ThinkingDelta == "" && event.TextDelta == "" {
			return
		}
		lastOutput = event.At
		progress.ThinkChars += utf8.RuneCountInString(event.ThinkingDelta)
		progress.TextChars += utf8.RuneCountInString(event.TextDelta)
		if onProgress != nil {
			preview = append(preview, []rune(event.ThinkingDelta)...)
			preview = append(preview, []rune(event.TextDelta)...)
			if len(preview) > 500 {
				preview = preview[len(preview)-500:]
			}
		}
	})
	close(finished)
	reporter.Wait()
	final := snapshot()
	if onProgress != nil {
		onProgress(final)
	}
	chars := final.TextChars + final.ThinkChars
	if err == nil && res.StreamedEvents > 0 && !res.SawDone && (chars == 0 || res.InvalidFrame) {
		err = errors.New("回复未完成")
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		switch {
		case chars > 0:
			err = drawingError{fmt.Sprintf("已收到 %d 字，但在最后输出后静默 %.0fs 未完成（疑似中转断流或输出未闭合）", chars, final.IdleSec), err}
		case res.StatusCode == 200:
			err = drawingError{fmt.Sprintf("连接已建立，但等待 %.1fs 全程未收到任何回复内容（建议切换低思考重试，或检查中转线路）", final.ElapsedSec), err}
		case errors.Is(err, context.DeadlineExceeded):
			err = drawingError{fmt.Sprintf("等待 %.1fs 仍未建立连接，请检查中转线路。", final.ElapsedSec), err}
		}
	}
	return res, final.ElapsedSec, err
}

func RunPelican2D(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, timeoutSec int, customPrompt ...string) (string, float64, int, error) {
	return RunPelican2DWithProgress(ctx, client, cfg, model, effort, timeoutSec, nil, customPrompt...)
}

func RunPelican2DWithProgress(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, timeoutSec int, onProgress func(PelicanProgress), customPrompt ...string) (string, float64, int, error) {
	prompt := pelican2DPrompt
	if len(customPrompt) > 0 && strings.TrimSpace(customPrompt[0]) != "" {
		prompt = customPrompt[0]
	}
	res, dur, err := streamDrawing(ctx, client, cfg, model, effort, timeoutSec, "2d", prompt, onProgress)
	if err != nil {
		return "", dur, 0, err
	}
	svg, nodes := ExtractAndSanitizeSVG(res.Text)
	if svg == "" {
		low := strings.ToLower(res.Text)
		switch {
		case strings.TrimSpace(res.Text) == "":
			return "", dur, 0, errors.New("模型未返回正文内容（思考过程可能耗尽了输出额度，可尝试降低思考强度）")
		case strings.Contains(low, "<svg"):
			return "", dur, 0, errors.New("模型输出的 SVG 未闭合（被截断），可尝试降低思考强度")
		default:
			return "", dur, 0, errors.New("模型回复中未提取到有效的 <svg> 代码")
		}
	}
	return svg, dur, nodes, nil
}

func RunPelican3D(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, timeoutSec int, customPrompt ...string) (string, float64, error) {
	return RunPelican3DWithProgress(ctx, client, cfg, model, effort, timeoutSec, nil, customPrompt...)
}

func RunPelican3DWithProgress(ctx context.Context, client *provider.Client, cfg provider.ChannelConfig, model, effort string, timeoutSec int, onProgress func(PelicanProgress), customPrompt ...string) (string, float64, error) {
	prompt := pelican3DPrompt
	if len(customPrompt) > 0 && strings.TrimSpace(customPrompt[0]) != "" {
		prompt = customPrompt[0]
	}
	res, dur, err := streamDrawing(ctx, client, cfg, model, effort, timeoutSec, "3d", prompt, onProgress)
	if err != nil {
		return "", dur, err
	}
	html := Extract3DHTML(res.Text)
	if html == "" {
		low := strings.ToLower(res.Text)
		switch {
		case strings.TrimSpace(res.Text) == "":
			return "", dur, errors.New("模型未返回正文内容（思考过程可能耗尽了输出额度，可尝试降低思考强度）")
		case strings.Contains(low, "<html") || strings.Contains(low, "<canvas"):
			return "", dur, errors.New("模型输出的 3D HTML 未闭合（被截断），可尝试降低思考强度")
		default:
			return "", dur, errors.New("模型回复中未提取到有效的 3D HTML 代码")
		}
	}
	return html, dur, nil
}
