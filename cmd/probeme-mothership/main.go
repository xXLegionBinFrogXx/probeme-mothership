// Command probeme-mothership exposes node_* / DCGM_FI_DEV_* / pme_* on /metrics.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/buildinfo"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/config"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/host"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/metrics"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/probe"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/provider"
	"github.com/xXLegionBinFrogXx/probeme-mothership/internal/server"
)

func main() { os.Exit(run()) }

func run() int {
	cfg, showVersion, err := config.Load(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "config error:", err)
		return 1
	}
	if showVersion {
		fmt.Println(buildinfo.String())
		return 0
	}

	logger := newLogger(cfg.LogLevel)
	logger.Info("starting probeme-mothership",
		"version", buildinfo.Version,
		"commit", buildinfo.Commit,
		"providers", strings.Join(cfg.Providers, ","),
		"provider_dir", cfg.ProviderDir,
		"probe.interval", cfg.ProbeInterval,
		"probe.timeout", cfg.ProbeTimeout,
		"web.listen-address", cfg.ListenAddress)

	loaded, err := provider.Load(provider.Options{
		Explicit: cfg.Providers,
		Dir:      cfg.ProviderDir,
		Logger:   logger,
	})
	if err != nil {
		logger.Error("provider load failed", "err", err)
		return 1
	}
	// Never Destroy/dlclose a provider while a timed-out collect is still inside it.
	drained := true
	defer func() {
		if !drained {
			logger.Warn("provider collect still running at shutdown; skipping provider teardown")
			return
		}
		for _, l := range loaded {
			l.Provider.Destroy()
			l.Provider.Close()
		}
	}()

	if len(loaded) == 0 && cfg.RequireProvider {
		logger.Error("no usable provider and --require-provider set")
		return 2
	}
	if len(loaded) == 0 {
		logger.Warn("running without providers; only host collectors and pme_* self metrics will be exported")
	}

	pub := probe.NewPublished()
	self := probe.NewSelfMetrics(pub)
	ticker, err := probe.NewTicker(loaded, hostReader(cfg.Host), pub, self, cfg.ProbeInterval, cfg.ProbeTimeout, logger)
	if err != nil {
		logger.Error("probe ticker init failed", "err", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var workers sync.WaitGroup
	tickerDone := make(chan struct{})
	go func() {
		defer close(tickerDone)
		ticker.Run(ctx)
	}()
	for _, p := range pollers(cfg.Host, pub, self, logger) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			p.Run(ctx)
		}()
	}

	reg := prometheus.NewRegistry()
	reg.MustRegister(self.Collectors()...)
	reg.MustRegister(metrics.NewCollector(pub, metrics.NewFilters(
		cfg.Filters.MountPointsExclude,
		cfg.Filters.FSTypesExclude,
		cfg.Filters.NetDevicesExclude,
		cfg.Filters.DiskDevicesExclude,
		cfg.Filters.HwmonChipExclude,
		cfg.Filters.HwmonSensorExclude,
	), self.Dropped))

	srv := server.New(cfg.ListenAddress, reg, pub.Ready, logger)
	srvErr := make(chan error, 1)
	go func() { srvErr <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", cfg.ListenAddress)

	code := 0
	select {
	case err := <-srvErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "err", err)
			code = 1
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http shutdown", "err", err)
	}
	stop()
	<-tickerDone
	drained = ticker.Drain(cfg.ProbeTimeout)
	workers.Wait()
	logger.Info("stopped")
	return code
}

func hostReader(h config.Host) *host.Reader {
	if !h.CPUInfo && !h.Hwmon && !h.EDAC && !h.ZFS {
		return nil
	}
	return &host.Reader{
		ProcPath: h.ProcPath,
		SysPath:  h.SysPath,
		CPU:      h.CPUInfo,
		Hwmon:    h.Hwmon,
		EDAC:     h.EDAC,
		ZFS:      h.ZFS,
	}
}

func pollers(h config.Host, pub *probe.Published, self *probe.SelfMetrics, logger *slog.Logger) []*probe.Poller {
	var ps []*probe.Poller
	if h.Smartctl {
		if path, err := exec.LookPath(h.SmartctlPath); err != nil {
			logger.Info("smartctl collector disabled", "err", err)
		} else {
			s := &host.Smartctl{Path: path, Timeout: h.SmartctlTimeout, Run: host.ExecRunner}
			ps = append(ps, probe.NewSmartPoller(s, pub, self, h.SmartctlInterval, logger))
		}
	}
	if h.Zpool {
		if path, err := exec.LookPath(h.ZpoolPath); err != nil {
			logger.Info("zpool collector disabled", "err", err)
		} else {
			z := &host.Zpool{Path: path, Timeout: h.ZpoolTimeout, Run: host.ExecRunner}
			ps = append(ps, probe.NewZpoolPoller(z, pub, self, h.ZpoolInterval, logger))
		}
	}
	return ps
}

func newLogger(level string) *slog.Logger {
	var lv slog.Level
	switch level {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lv}))
}
