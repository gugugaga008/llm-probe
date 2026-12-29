package probe

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modellens/internal/provider"
)

func TestExtractAndSanitizeSVG(t *testing.T) {
	raw := "Here is your drawing:\n```svg\n<svg viewBox=\"0 0 100 100\" onload=\"alert(1)\"><script>evil()</script><circle cx=\"50\" cy=\"50\" r=\"20\" onclick=\"bad()\"/><path d=\"M0 0 L10 10\"/></svg>\n```"
	svg, nodes := ExtractAndSanitizeSVG(raw)
	if nodes != 2 {
		t.Fatalf("expected 2 vector nodes, got %d", nodes)
	}
	low := strings.ToLower(svg)
	if strings.Contains(low, "<script") || strings.Contains(low, "onload") || strings.Contains(low, "onclick") {
		t.Fatalf("unsanitized SVG: %s", svg)
	}
}

func TestComputeCadenceSmoothVsBuffered(t *testing.T) {
	start := time.Now()
	var smoothChunks []time.Time
	for i := 0; i < 16; i++ {
		smoothChunks = append(smoothChunks, start.Add(time.Duration(i*100)*time.Millisecond))
	}
	cad, smooth := ComputeCadence(start, start.Add(1600*time.Millisecond), smoothChunks)
	if len(cad) != 16 || !smooth {
		t.Fatalf("expected smooth=true, got smooth=%v cad=%v", smooth, cad)
	}

	// Buffered / fake stream: long silence then dump all chunks into last instant
	bufChunks := []time.Time{
		start.Add(1500 * time.Millisecond),
		start.Add(1505 * time.Millisecond),
		start.Add(1510 * time.Millisecond),
	}
	_, smooth2 := ComputeCadence(start, start.Add(1520*time.Millisecond), bufChunks)
	if smooth2 {
		t.Fatalf("expected fake stream smooth=false")
	}
}

func TestNormalizeModelKeyStripsNamespace(t *testing.T) {
	cases := map[string]string{
		"auto/kimi-k3.2-flash":     "kimi-k3.2-flash",
		"group/auto-kimi-k3.2":     "auto-kimi-k3.2",
		"openai/gpt-5.4-20260301":  "gpt-5.4",
		"anthropic/claude-opus-4":  "claude-opus-4",
		"GPT-6.3-Astra@latest":     "gpt-6.3-astra",
	}
	for in, want := range cases {
		if got := normalizeModelKey(in); got != want {
			t.Fatalf("normalizeModelKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAnimatedSVGAndRandomDraw(t *testing.T) {
	spec := RollDrawPrompt(DrawModeRandom)
	if spec.Mode != DrawModeRandom || spec.Title == "" || !strings.Contains(spec.Title, "，") {
		t.Fatalf("unexpected random draw spec: %+v", spec)
	}
	classic := RollDrawPrompt(DrawModePelican)
	if classic.Mode != DrawModePelican || classic.Title != classicPelicanTitle {
		t.Fatalf("unexpected classic spec: %+v", classic)
	}
	raw := `<svg viewBox="0 0 800 500"><style>@keyframes bob{0%{transform:translateY(0)}}</style><image href="https://evil.example/x.png"/><g><circle cx="10" cy="10" r="5"><animate attributeName="r" values="5;8;5" dur="2s"/></circle></g></svg>`
	svg, nodes := ExtractAndSanitizeSVG(raw)
	if nodes != 1 {
		t.Fatalf("expected 1 node, got %d", nodes)
	}
	if !strings.Contains(svg, "@keyframes") || !strings.Contains(svg, "<animate") {
		t.Fatalf("expected animations preserved: %s", svg)
	}
	if strings.Contains(svg, "evil.example") {
		t.Fatalf("expected external href stripped: %s", svg)
	}
}

func TestReadRefModelsFromCache(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "lmfpd-data.bin")
	payload := []byte(`{"models":[{"id":"gpt-6.3-astra","display_name":"gpt-6.3-astra","family":"gpt","family_name":"GPT"},{"id":"kimi-k3.2-flash","display_name":"kimi-k3.2-flash","family":"kimi","family_name":"Kimi"},{"id":"claude-opus-4","display_name":"claude-opus-4","family":"claude","family_name":"Claude"}]}`)
	buf := make([]byte, 4+len(payload)+8)
	binary.LittleEndian.PutUint32(buf[:4], uint32(len(payload)))
	copy(buf[4:], payload)
	if err := os.WriteFile(p, buf, 0o644); err != nil {
		t.Fatalf("write fake cache failed: %v", err)
	}
	models := readRefModelsFromCache(p)
	if len(models) != 3 {
		t.Fatalf("expected 3 models, got %d", len(models))
	}
	if models[0].FamilyName != "Claude" || models[1].FamilyName != "GPT" || models[2].FamilyName != "Kimi" {
		t.Fatalf("unexpected sort order: %+v", models)
	}
}

func TestDrawPoolAndRootSVGNormalization(t *testing.T) {
	subjects, actions, scenes := DrawPool()
	if len(subjects) == 0 || len(actions) == 0 || len(scenes) == 0 {
		t.Fatalf("expected non-empty draw pools, got %d/%d/%d", len(subjects), len(actions), len(scenes))
	}
	origFirst := subjects[0]
	subjects[0] = "MUTATED"
	subjects2, _, _ := DrawPool()
	if subjects2[0] != origFirst {
		t.Fatalf("DrawPool did not return a defensive copy: got %q, want %q", subjects2[0], origFirst)
	}

	// Derives viewBox from numeric width/height, strips root width/height, preserves inner rect width/height, sets preserveAspectRatio.
	rawDerived := `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="360" preserveAspectRatio="none" stroke-width="2"><rect x="1" y="2" width="10" height="20"/></svg>`
	svg1, nodes1 := ExtractAndSanitizeSVG(rawDerived)
	if nodes1 != 1 {
		t.Fatalf("expected 1 node, got %d", nodes1)
	}
	open1 := svg1[:strings.Index(svg1, ">")+1]
	if !strings.Contains(open1, `viewBox="0 0 640 360"`) {
		t.Fatalf("expected derived viewBox in root tag, got %s", open1)
	}
	if strings.Contains(open1, ` width=`) || strings.Contains(open1, ` height=`) {
		t.Fatalf("expected root width/height stripped, got %s", open1)
	}
	if !strings.Contains(open1, `stroke-width="2"`) {
		t.Fatalf("expected stroke-width preserved, got %s", open1)
	}
	if !strings.Contains(open1, `preserveAspectRatio="xMidYMid meet"`) {
		t.Fatalf("expected preserveAspectRatio normalized, got %s", open1)
	}
	if !strings.Contains(svg1, `<rect x="1" y="2" width="10" height="20"/>`) {
		t.Fatalf("expected inner rect width/height untouched, got %s", svg1)
	}

	// Fallback viewBox when width/height are missing or non-numeric.
	rawFallback := `<svg width="100%" height="auto"><circle cx="10" cy="10" r="5"/></svg>`
	svg2, _ := ExtractAndSanitizeSVG(rawFallback)
	open2 := svg2[:strings.Index(svg2, ">")+1]
	if !strings.Contains(open2, `viewBox="0 0 800 500"`) {
		t.Fatalf("expected fallback viewBox, got %s", open2)
	}
	if strings.Contains(open2, `width=`) || strings.Contains(open2, `height=`) {
		t.Fatalf("expected root percentage/auto width/height stripped, got %s", open2)
	}
	if !strings.Contains(open2, `preserveAspectRatio="xMidYMid meet"`) {
		t.Fatalf("expected preserveAspectRatio set, got %s", open2)
	}
}

func TestDrawTimeoutResolutionAndValidation(t *testing.T) {
	resolveCases := []struct {
		raw  string
		want int
	}{
		{"", DefaultDrawTimeoutSec},
		{"   ", DefaultDrawTimeoutSec},
		{"abc", DefaultDrawTimeoutSec},
		{"0", DefaultDrawTimeoutSec},
		{"-120", DefaultDrawTimeoutSec},
		{"15", MinDrawTimeoutSec},
		{"59", MinDrawTimeoutSec},
		{"60", 60},
		{" 600 ", 600},
		{"1800", 1800},
		{"3600", 3600},
		{"3601", MaxDrawTimeoutSec},
		{"99999", MaxDrawTimeoutSec},
	}
	for _, tc := range resolveCases {
		if got := ResolveDrawTimeoutSec(tc.raw); got != tc.want {
			t.Fatalf("ResolveDrawTimeoutSec(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}

	validCases := map[string]int{
		"60":    60,
		"300":   300,
		" 600 ": 600,
		"3600":  3600,
	}
	for raw, want := range validCases {
		got, err := ValidateDrawTimeoutSec(raw)
		if err != nil || got != want {
			t.Fatalf("ValidateDrawTimeoutSec(%q) = (%d, %v), want (%d, nil)", raw, got, err, want)
		}
	}

	invalidCases := []string{"", " ", "abc", "12.5", "0", "-60", "59", "3601"}
	for _, raw := range invalidCases {
		if _, err := ValidateDrawTimeoutSec(raw); err == nil {
			t.Fatalf("ValidateDrawTimeoutSec(%q) expected error, got nil", raw)
		}
	}

	// Verify resolvePelicanConfig overrides smaller channel default timeout and preserves Duration via cfg.Timeout().
	baseCfg := provider.ChannelConfig{TimeoutSec: 60}
	pDefault := resolvePelicanConfig(baseCfg, 0)
	if pDefault.TimeoutSec != DefaultDrawTimeoutSec || pDefault.Timeout() != 600*time.Second {
		t.Fatalf("expected default 600s timeout, got TimeoutSec=%d Timeout()=%v", pDefault.TimeoutSec, pDefault.Timeout())
	}
	pCustom := resolvePelicanConfig(baseCfg, 1800)
	if pCustom.TimeoutSec != 1800 || pCustom.Timeout() != 1800*time.Second {
		t.Fatalf("expected custom 1800s timeout, got TimeoutSec=%d Timeout()=%v", pCustom.TimeoutSec, pCustom.Timeout())
	}
	pClampedLow := resolvePelicanConfig(baseCfg, 10)
	if pClampedLow.TimeoutSec != MinDrawTimeoutSec || pClampedLow.Timeout() != 60*time.Second {
		t.Fatalf("expected clamped 60s timeout, got TimeoutSec=%d Timeout()=%v", pClampedLow.TimeoutSec, pClampedLow.Timeout())
	}
}
