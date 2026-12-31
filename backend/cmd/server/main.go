package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/config"
	"go-ai-baseline/internal/db"
	"go-ai-baseline/internal/httpapi"
	"go-ai-baseline/internal/iot"
	"go-ai-baseline/internal/migrate"
	"go-ai-baseline/internal/thingmodel"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited", "err", err)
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

	registry, err := thingmodel.LoadEmbedded()
	if err != nil {
		return err
	}
	logger.Info("thing models loaded", "models", len(registry.ModelSummaries()))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	tsPool, err := db.Connect(ctx, cfg.TimeseriesURL)
	if err != nil {
		return err
	}
	defer tsPool.Close()

	if err := migrate.VerifyBusiness(ctx, pool); err != nil {
		return err
	}
	if err := migrate.VerifyTimeseries(ctx, tsPool); err != nil {
		return err
	}
	logger.Info("database schemas are up to date")

	adapters, err := access.NewRegistry(access.NewSimA(), access.NewSimB())
	if err != nil {
		return err
	}
	svc := iot.NewService(iot.NewPostgresStore(pool), iot.NewTimeseriesPG(tsPool), registry)
	svc.SetAdapters(adapters)
	defer svc.Close()
	handler := httpapi.New(httpapi.Deps{
		Iot:         svc,
		Logger:      logger,
		CORSOrigins: cfg.CORSOrigins,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	if err := l.UnmarshalText([]byte(level)); err != nil {
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}
