package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hamidovnorbek/task/internal/api"
	"github.com/hamidovnorbek/task/internal/config"
	"github.com/hamidovnorbek/task/internal/repository"
	"github.com/hamidovnorbek/task/internal/service"
)

// Compile-time guarantee that the concrete repository satisfies the interface
// the service declares.
var _ service.DriverRepository = (*repository.DriverRepository)(nil)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	// Root context is cancelled on SIGINT/SIGTERM; this drives graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return fmt.Errorf("create db pool: %w", err)
	}
	// Closed only after the HTTP server has fully drained (see below); deferring
	// here guarantees it runs on every exit path once Shutdown has returned.
	defer pool.Close()

	// Fail fast if the database is unreachable at startup.
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := pool.Ping(pingCtx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	logger.Info("connected to database")

	repo := repository.NewDriverRepository(pool)
	svc := service.NewDriverService(repo)
	handlers := api.NewHandlers(svc)

	metrics := api.NewMetrics()
	rateLimiter := api.NewRateLimiter(ctx, cfg.RateLimitRPS, cfg.RateLimitBurst)
	router := api.NewRouter(api.RouterDeps{
		Handlers: handlers,
		Healthz:  api.Health(pool),
		Metrics:  metrics.Handler(),
		Middlewares: []func(http.Handler) http.Handler{
			api.RequestLogger(logger), // outermost: logs every response, including 429s
			metrics.Middleware,        // records status, so 429s are counted too
			rateLimiter.Middleware,
		},
	})

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "port", cfg.HTTPPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining in-flight requests")
	}

	// Use a fresh context: ctx is already cancelled by the signal, so reusing it
	// would abort shutdown immediately.
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("server stopped cleanly")
	return nil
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
