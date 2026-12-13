// Command trackingfob-fetcher fetches feeds, runs the daily retention batch
// (03:00 JST) and the recommendation discovery jobs (docs/design.md 4.6, 4.7).
//
// Usage:
//
//	trackingfob-fetcher            run the worker (default)
//	trackingfob-fetcher retention  run the retention batch once and exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jedipunkz/trackingfob/api/internal/config"
	"github.com/jedipunkz/trackingfob/api/internal/database"
	"github.com/jedipunkz/trackingfob/api/internal/discovery"
	"github.com/jedipunkz/trackingfob/api/internal/feed"
	"github.com/jedipunkz/trackingfob/api/internal/retention"
	"github.com/jedipunkz/trackingfob/api/internal/safehttp"
	"github.com/jedipunkz/trackingfob/api/internal/worker"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const startupDBTimeout = 30 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("trackingfob-fetcher exited with error", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	mode := "run"
	if len(args) > 0 {
		mode = args[0]
	}
	switch mode {
	case "run", "retention":
	case "version":
		fmt.Println(version)
		return nil
	default:
		return fmt.Errorf("unknown command %q (want run, retention, version)", mode)
	}

	cfg, err := config.LoadFetcher()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(logger)
	if cfg.AllowPrivateNetworks {
		logger.Warn("ALLOW_PRIVATE_NETWORKS is enabled: SSRF protection is off (local testing only)")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL(), startupDBTimeout)
	if err != nil {
		return fmt.Errorf("database %s:%d: %w", cfg.DBHost, cfg.DBPort, err)
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, logger); err != nil {
		return err
	}

	batch := &retention.Batch{Pool: pool, Days: cfg.RetentionDays, MaxPerFeed: cfg.RetentionMaxPerFeed, Logger: logger}
	if mode == "retention" {
		res, err := batch.Run(ctx)
		if err != nil {
			return err
		}
		logger.Info("retention batch finished", "deleted_old", res.Old, "deleted_excess", res.Excess, "deleted_refresh_tokens", res.RefreshTokens)
		return nil
	}

	client := safehttp.New(safehttp.Options{Version: version, AllowPrivateNetworks: cfg.AllowPrivateNetworks})
	sanitizer := feed.NewSanitizer()
	feeds := &feed.Service{Client: client, Pool: pool, Sanitizer: sanitizer, RetentionDays: cfg.RetentionDays, Logger: logger}
	sched := &worker.Scheduler{
		Pool: pool, Feeds: feeds, Concurrency: cfg.FetchConcurrency, PerHost: cfg.FetchPerHost,
		Poll: cfg.FetchPollInterval, Logger: logger,
	}
	tok, err := discovery.DefaultTokenizer()
	if err != nil {
		return fmt.Errorf("load tokenizer: %w", err)
	}
	keyer := discovery.NewSiteKeyer(cfg.DiscoveryPlatformHosts, cfg.DiscoveryExcludedDomains)
	runner := &discovery.Runner{
		Pool: pool, Client: client, Keyer: keyer, Tokenizer: tok, Sanitizer: sanitizer, Logger: logger,
		External: &discovery.External{
			Client: client, Keyer: keyer, Logger: logger,
			Budget: &discovery.Budget{Load: discovery.LoadExternalCalls(pool)},
			Limits: discovery.Limits{
				HN: cfg.DiscoveryHNDailyLimit, Mastodon: cfg.DiscoveryMastodonDailyLimit, Hatena: cfg.DiscoveryHatenaDailyLimit,
			},
		},
	}

	logger.Info("fetcher started", "version", version, "concurrency", cfg.FetchConcurrency, "per_host", cfg.FetchPerHost)
	var wg sync.WaitGroup
	wg.Go(func() { sched.Run(ctx) })
	wg.Go(func() { batch.Loop(ctx) })
	wg.Go(func() { runner.Loop(ctx) })
	<-ctx.Done()
	logger.Info("shutting down; waiting for in-flight work")
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Minute):
		return errors.New("shutdown timed out")
	}
	return nil
}
