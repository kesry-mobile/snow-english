// Command server runs the Snow English HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kesry-mobile/snow-english/server/internal/bootstrap"
	"github.com/kesry-mobile/snow-english/server/internal/config"
	"github.com/kesry-mobile/snow-english/server/internal/enrich"
	"github.com/kesry-mobile/snow-english/server/internal/httpapi"
	"github.com/kesry-mobile/snow-english/server/internal/seed"
	"github.com/kesry-mobile/snow-english/server/internal/store"
)

// Build metadata, injected with -ldflags "-X main.version=... -X main.commit=... -X main.buildTime=...".
var (
	version   = "dev"
	commit    = "unknown"
	buildTime = "unknown"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	logger := newLogger(cfg.LogLevel)
	if cfg.GeneratedSecret {
		logger.Warn("SNOW_JWT_SECRET 未设置，已生成临时随机密钥；重启后已签发的 token 全部失效，生产环境请务必设置")
	} else if config.WeakJWTSecret(cfg.JWTSecret) {
		// Startup continues: only warn, and never log the secret itself.
		logger.Warn("SNOW_JWT_SECRET 强度过低（少于 32 字节或仍为文档中的占位值），请更换为足够长的随机字符串")
	}
	if err := run(cfg, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl}))
}

func run(cfg *config.Config, logger *slog.Logger) error {
	if dir := filepath.Dir(cfg.DBPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create database directory: %w", err)
		}
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer func() {
		if cerr := st.Close(); cerr != nil {
			logger.Warn("close store", "error", cerr)
		}
	}()

	if cfg.Seed {
		if err := seed.Seed(context.Background(), st); err != nil {
			return fmt.Errorf("seed content: %w", err)
		}
		logger.Info("seed content ready")
	}

	bootCtx := context.Background()
	if err := bootstrap.EnsureAdmin(bootCtx, st, cfg.AdminUsername, cfg.AdminPassword, logger, os.Stdout); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}
	inserted, err := bootstrap.InitRegistrationMode(bootCtx, st, cfg.RegistrationMode)
	if err != nil {
		return fmt.Errorf("init registration mode: %w", err)
	}
	if inserted {
		logger.Info("registration mode initialized", "mode", cfg.RegistrationMode)
	}

	// Background wordbook translation enrichment. Enqueueing never blocks
	// request handling; the worker fills missing translations from the online
	// dictionary and caches them in word_translations. SNOW_ENRICH_RATE caps
	// the dictionary lookups per hour (0 = unlimited) so that word collection
	// cannot trigger unbounded third-party requests.
	var enricher *enrich.Worker
	if cfg.Enrich {
		enricher = enrich.New(enrich.Options{Store: st, Logger: logger, LookupBudget: cfg.EnrichRate})
		enricher.Start()
		defer enricher.Close()
		if err := enricher.Backfill(bootCtx); err != nil {
			logger.Warn("enrich backfill failed", "error", err)
		}
	}

	opts := httpapi.Options{
		Store:   st,
		Config:  cfg,
		Logger:  logger,
		Version: version,
		Commit:  commit,
		BuiltAt: buildTime,
	}
	if enricher != nil {
		opts.Enrich = enricher
	}
	handler := httpapi.New(opts)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening",
			"addr", cfg.Addr,
			"db", cfg.DBPath,
			"version", version,
			"commit", commit,
			"contentVersion", "embedded",
		)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining connections")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		logger.Info("server stopped")
		return nil
	}
}
