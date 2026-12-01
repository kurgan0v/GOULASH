// Command server runs the supplier search service: the HTTP API, the searches in the background and, when STATIC_DIR is set, the web interface.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"goulash/internal/apify"
	"goulash/internal/config"
	"goulash/internal/dadata"
	"goulash/internal/fetch"
	"goulash/internal/finder"
	"goulash/internal/girbo"
	"goulash/internal/httpapi"
	"goulash/internal/llm"
	"goulash/internal/pbnalog"
	"goulash/internal/storage"
	"goulash/internal/yandex"
)

const (
	startTimeout    = time.Minute
	shutdownTimeout = 30 * time.Second
	pruneEvery      = time.Hour
	dbPoolSize      = 20
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := storage.Open(cfg.DatabaseURL, dbPoolSize)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := start(ctx, db, logger); err != nil {
		return err
	}

	f := &finder.Finder{
		Maps:       apify.New(cfg.ApifyKey),
		Search:     yandex.New(cfg.YandexKey, cfg.YandexFolder),
		Pages:      fetch.New(),
		Model:      llm.New(cfg.OpenRouterKey, cfg.Model),
		Register:   dadata.New(cfg.DaDataKey),
		Statements: girbo.New(),
		Registry:   pbnalog.New(),
		Store:      db,
		Logger:     logger,
		Now:        time.Now,
		RubPerUSD:  cfg.RubPerUSD,
	}
	// Searches get their own context: on shutdown the server first stops taking requests, then the searches are told to stop and recorded as interrupted.
	searchCtx, stopSearches := context.WithCancel(context.WithoutCancel(ctx))
	runner := finder.NewRunner(searchCtx, f, cfg.ParallelSearches)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.New(httpapi.Options{
			Store: db, Runner: runner, Logger: logger,
			TrustedProxies: cfg.TrustedProxies, CookieSecure: cfg.CookieSecure,
			DailySearchBudget: cfg.DailySearchBudget, StaticDir: cfg.StaticDir,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	var wg sync.WaitGroup
	wg.Go(func() { pruneLimits(ctx, db, logger) })
	serveErr := make(chan error, 1)
	wg.Go(func() { serveErr <- srv.ListenAndServe() })
	logger.Info("server started", "addr", cfg.HTTPAddr, "model", cfg.Model, "static", cfg.StaticDir != "")

	select {
	case err = <-serveErr:
	case <-ctx.Done():
	}
	// Also stops the background loops when the server failed to listen rather than got a signal.
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if serr := srv.Shutdown(shutdownCtx); serr != nil {
		logger.Error("shutting down the HTTP server", "err", serr)
	}
	stopSearches()
	runner.Wait()
	wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// start prepares the database: the schema, and the searches a previous process left running, which nobody will finish now.
func start(ctx context.Context, db *storage.DB, logger *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	n, err := db.FailInterrupted(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		logger.Warn("searches left running by the previous process were marked interrupted", "count", n)
	}
	return nil
}

func pruneLimits(ctx context.Context, db *storage.DB, logger *slog.Logger) {
	t := time.NewTicker(pruneEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := db.PruneLimits(pctx); err != nil {
				logger.Warn("pruning rate limits", "err", err)
			}
			cancel()
		}
	}
}
