package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"time"

	"modellens/internal/api"
	"modellens/internal/config"
	"modellens/internal/logger"
	"modellens/internal/probe"
	"modellens/internal/provider"
	"modellens/internal/runner"
	"modellens/internal/scheduler"
	"modellens/internal/store"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "", "Root data directory (auto-isolated under ModelLens-Data/)")
	flag.Parse()

	root := *dataDir
	if root == "" {
		root = config.DefaultRootDir()
	}
	isolatedDir, err := config.EnsureDir(root)
	if err != nil {
		log.Fatalf("invalid data directory %q: %v", root, err)
	}

	st, err := store.Open(isolatedDir)
	if err != nil {
		log.Fatalf("open sqlite failed: %v", err)
	}
	defer st.Close()

	lg, err := logger.New(isolatedDir)
	if err != nil {
		log.Fatalf("init logger failed: %v", err)
	}
	defer lg.Close()

	client := provider.NewClient()
	client.Logger = lg
	savedSettings, _ := st.GetSettings()
	pCfg := client.ConfigureProxy(context.Background(), savedSettings["proxy_mode"], savedSettings["proxy_url"])
	fpMgr := probe.NewFingerprintManager(isolatedDir)

	// Warm up Dubias reference library in background without blocking startup.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if _, err := fpMgr.EnsureLoaded(ctx); err != nil {
			log.Printf("dubias library warm-up deferred: %v", err)
			lg.Warn("fingerprint", "Dubias 指纹库预热延迟", map[string]any{"error": err.Error()})
		} else {
			info := fpMgr.Info()
			lg.Info("fingerprint", fmt.Sprintf("Dubias 指纹库已就绪 (%d 模型)", info.ModelCount), map[string]any{"version": info.Version})
		}
	}()

	rn := runner.New(st, client, fpMgr, lg)
	plans := scheduler.New(st, rn)
	go plans.Run(context.Background())

	distFS, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		log.Fatalf("embedded web/dist missing: %v", err)
	}

	srv := api.NewServer(st, client, fpMgr, rn, plans, lg, isolatedDir, distFS)
	proxyLine := "直连模式"
	if pCfg.EffectiveEnabled && pCfg.EffectiveURL != "" {
		proxyLine = fmt.Sprintf("已开启 (%s, 模式: %s)", pCfg.EffectiveURL, pCfg.Mode)
	} else if pCfg.Mode == "off" {
		proxyLine = "直连模式 (已手动关闭)"
	}
	lg.Info("system", fmt.Sprintf("ModelLens 镜测已启动 http://%s", *addr), map[string]any{"dataDir": isolatedDir, "logDir": lg.LogDir(), "proxy": proxyLine})
	fmt.Printf("\n  ModelLens 镜测已启动\n  访问地址: http://%s\n  数据目录: %s\n  日志目录: %s\n  网络代理: %s\n\n", *addr, isolatedDir, lg.LogDir(), proxyLine)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
