package provider

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProxyCandidate describes one reachable local or environment-configured proxy.
type ProxyCandidate struct {
	URL       string `json:"url"`
	Label     string `json:"label"`
	Source    string `json:"source"` // "env" | "port"
	Port      int    `json:"port,omitempty"`
	Reachable bool   `json:"reachable"`
}

// ProxyConfig represents both the user's preference and the effective runtime proxy state.
type ProxyConfig struct {
	Mode             string           `json:"mode"` // "auto" | "on" | "off"
	URL              string           `json:"url"`
	EffectiveEnabled bool             `json:"effectiveEnabled"`
	EffectiveURL     string           `json:"effectiveUrl"`
	Detected         []ProxyCandidate `json:"detected"`
}

type commonProxyPort struct {
	port   int
	scheme string
	label  string
}

var commonProxyPorts = []commonProxyPort{
	{7890, "http", "Clash / Mihomo"},
	{7897, "http", "Clash Verge / Mihomo"},
	{7891, "socks5", "Clash SOCKS5"},
	{10808, "http", "v2rayN / Xray"},
	{10809, "http", "v2rayN HTTP"},
	{1087, "http", "V2RayU / ClashX"},
	{1080, "socks5", "通用 SOCKS5"},
	{1086, "socks5", "ShadowsocksX-NG"},
	{6152, "http", "Surge HTTP"},
	{6153, "socks5", "Surge SOCKS5"},
	{2080, "http", "Sing-box / Nekoray"},
	{2081, "http", "Sing-box HTTP"},
	{8118, "http", "Privoxy"},
	{8888, "http", "Charles / Proxyman"},
	{9090, "http", "通用本地代理"},
	{12334, "http", "Hiddify"},
	{20171, "http", "v2rayA HTTP"},
}

func normalizeProxyURL(raw string) (*url.URL, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, "", fmt.Errorf("empty proxy url")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, "", err
	}
	if u.Host == "" {
		return nil, "", fmt.Errorf("invalid proxy host: %s", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, "", fmt.Errorf("unsupported proxy scheme: %s", u.Scheme)
	}
	return u, u.String(), nil
}

func isLocalBypassHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return true
	}
	if h == "localhost" || h == "127.0.0.1" || h == "::1" || strings.HasSuffix(h, ".local") {
		return true
	}
	return false
}

func probeTCP(ctx context.Context, addr string) bool {
	if addr == "" {
		return false
	}
	d := net.Dialer{Timeout: 150 * time.Millisecond}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func proxyDialAddr(u *url.URL) (string, int) {
	host := u.Hostname()
	portStr := u.Port()
	if portStr == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			portStr = "443"
		case "socks5", "socks5h":
			portStr = "1080"
		default:
			portStr = "80"
		}
	}
	port, _ := strconv.Atoi(portStr)
	return net.JoinHostPort(host, portStr), port
}

// DetectLocalProxies checks environment proxy variables and probes common local proxy ports concurrently.
// Only reachable candidates are returned (env candidates first, then common ports in priority order).
func DetectLocalProxies(ctx context.Context) []ProxyCandidate {
	if ctx == nil {
		ctx = context.Background()
	}

	envKeys := []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
	envSeen := map[string]bool{}
	var envCands []ProxyCandidate
	addrSeen := map[string]bool{}

	for _, k := range envKeys {
		val := strings.TrimSpace(os.Getenv(k))
		if val == "" {
			continue
		}
		u, norm, err := normalizeProxyURL(val)
		if err != nil || envSeen[norm] {
			continue
		}
		envSeen[norm] = true
		addr, port := proxyDialAddr(u)
		if !probeTCP(ctx, addr) {
			continue
		}
		addrSeen[addr] = true
		envCands = append(envCands, ProxyCandidate{
			URL:       norm,
			Label:     fmt.Sprintf("环境变量 (%s)", k),
			Source:    "env",
			Port:      port,
			Reachable: true,
		})
	}

	portResults := make([]*ProxyCandidate, len(commonProxyPorts))
	var wg sync.WaitGroup
	for i, cp := range commonProxyPorts {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cp.port))
		if addrSeen[addr] {
			continue
		}
		wg.Add(1)
		go func(idx int, spec commonProxyPort, dialAddr string) {
			defer wg.Done()
			if probeTCP(ctx, dialAddr) {
				portResults[idx] = &ProxyCandidate{
					URL:       fmt.Sprintf("%s://127.0.0.1:%d", spec.scheme, spec.port),
					Label:     spec.label,
					Source:    "port",
					Port:      spec.port,
					Reachable: true,
				}
			}
		}(i, cp, addr)
	}
	wg.Wait()

	out := make([]ProxyCandidate, 0, len(envCands)+4)
	out = append(out, envCands...)
	for _, r := range portResults {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out
}

// ConfigureProxy updates the Client's live proxy routing policy and probes reachable local proxies.
func (c *Client) ConfigureProxy(ctx context.Context, mode, customURL string) ProxyConfig {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m != "on" && m != "off" && m != "auto" {
		m = "auto"
	}
	customURL = strings.TrimSpace(customURL)
	detected := DetectLocalProxies(ctx)

	cfg := ProxyConfig{
		Mode:     m,
		URL:      customURL,
		Detected: detected,
	}

	var parsed *url.URL
	switch m {
	case "off":
		cfg.EffectiveEnabled = false
		cfg.EffectiveURL = ""
	case "on":
		raw := customURL
		if raw == "" && len(detected) > 0 {
			raw = detected[0].URL
		}
		if raw != "" {
			if u, norm, err := normalizeProxyURL(raw); err == nil {
				parsed = u
				cfg.EffectiveEnabled = true
				cfg.EffectiveURL = norm
			}
		}
	default: // "auto"
		if len(detected) > 0 {
			if u, norm, err := normalizeProxyURL(detected[0].URL); err == nil {
				parsed = u
				cfg.EffectiveEnabled = true
				cfg.EffectiveURL = norm
			}
		}
	}

	c.proxyMu.Lock()
	c.proxyCfg = cfg
	c.proxyParsed = parsed
	c.proxyMu.Unlock()
	if cfg.EffectiveEnabled {
		c.Logger.Info("proxy", fmt.Sprintf("代理已启用: %s (模式: %s, 探测到 %d 个端口)", cfg.EffectiveURL, cfg.Mode, len(cfg.Detected)), map[string]any{
			"mode":     cfg.Mode,
			"url":      cfg.EffectiveURL,
			"detected": len(cfg.Detected),
		})
	} else {
		c.Logger.Info("proxy", fmt.Sprintf("当前直连模式 (模式: %s, 探测到 %d 个端口)", cfg.Mode, len(cfg.Detected)), map[string]any{
			"mode":     cfg.Mode,
			"detected": len(cfg.Detected),
		})
	}
	return cfg
}

// ProxyStatus returns the current runtime proxy configuration snapshot.
func (c *Client) ProxyStatus() ProxyConfig {
	c.proxyMu.RLock()
	defer c.proxyMu.RUnlock()
	cp := c.proxyCfg
	if cp.Mode == "" {
		cp.Mode = "auto"
	}
	if cp.Detected == nil {
		cp.Detected = []ProxyCandidate{}
	}
	return cp
}

func (c *Client) resolveProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil || isLocalBypassHost(req.URL.Hostname()) {
		return nil, nil
	}
	c.proxyMu.RLock()
	defer c.proxyMu.RUnlock()
	if !c.proxyCfg.EffectiveEnabled || c.proxyParsed == nil {
		return nil, nil
	}
	return c.proxyParsed, nil
}
