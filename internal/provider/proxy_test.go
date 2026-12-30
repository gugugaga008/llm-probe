package provider

import (
	"context"
	"net/http"
	"testing"
)

func TestNormalizeProxyURL(t *testing.T) {
	u, norm, err := normalizeProxyURL("127.0.0.1:7890")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if norm != "http://127.0.0.1:7890" || u.Hostname() != "127.0.0.1" || u.Port() != "7890" {
		t.Fatalf("unexpected normalized proxy: %q (%v)", norm, u)
	}

	u2, norm2, err := normalizeProxyURL("socks5://127.0.0.1:1080")
	if err != nil {
		t.Fatalf("unexpected socks5 error: %v", err)
	}
	if norm2 != "socks5://127.0.0.1:1080" || u2.Scheme != "socks5" {
		t.Fatalf("unexpected socks5 url: %q", norm2)
	}

	if _, _, err := normalizeProxyURL("ftp://127.0.0.1:21"); err == nil {
		t.Fatalf("expected error for unsupported scheme")
	}
}

func TestResolveProxyModes(t *testing.T) {
	c := NewClient()
	ctx := context.Background()
	cfgCustom := c.ConfigureProxy(ctx, "custom", "http://192.0.2.1:7890")
	if cfgCustom.Mode != "custom" || cfgCustom.EffectiveURL != "http://192.0.2.1:7890" || !cfgCustom.EffectiveEnabled {
		t.Fatal("custom proxy was not applied")
	}

	// Mode off must never return a proxy URL.
	cfgOff := c.ConfigureProxy(ctx, "off", "http://127.0.0.1:7890")
	if cfgOff.EffectiveEnabled {
		t.Fatalf("expected proxy disabled in off mode")
	}
	extReq, _ := http.NewRequest("POST", "https://api.example.com/v1/chat/completions", nil)
	if p, err := c.resolveProxy(extReq); err != nil || p != nil {
		t.Fatalf("expected nil proxy in off mode, got %v err=%v", p, err)
	}

	// Mode on must proxy external hosts and bypass loopback/localhost.
	cfgOn := c.ConfigureProxy(ctx, "on", "127.0.0.1:7897")
	if !cfgOn.EffectiveEnabled || cfgOn.EffectiveURL != "http://127.0.0.1:7897" {
		t.Fatalf("expected proxy enabled to http://127.0.0.1:7897, got %+v", cfgOn)
	}
	p, err := c.resolveProxy(extReq)
	if err != nil || p == nil || p.String() != "http://127.0.0.1:7897" {
		t.Fatalf("expected external req to use proxy, got %v err=%v", p, err)
	}

	for _, localURL := range []string{"http://127.0.0.1:1234/v1", "http://localhost:8080/v1", "http://mac.local:8000/v1"} {
		lr, _ := http.NewRequest("GET", localURL, nil)
		if lp, err := c.resolveProxy(lr); err != nil || lp != nil {
			t.Fatalf("expected local host %s to bypass proxy, got %v err=%v", localURL, lp, err)
		}
	}
}

func TestAutoProxyPorts(t *testing.T) {
	ports := make(map[int]bool)
	for _, candidate := range commonProxyPorts {
		ports[candidate.port] = true
	}
	if ports[9090] {
		t.Fatal("Mihomo REST controller must not be auto-detected")
	}
	for _, port := range []int{7890, 7897, 10809, 10808, 1087, 8118, 20171} {
		if !ports[port] {
			t.Errorf("missing proxy port %d", port)
		}
	}
}
