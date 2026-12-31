// Command migrate 执行业务库与时序库的迁移脚本（应用启动不自动迁移），先业务后时序。
//
// 用法：APP_DATABASE_URL=... APP_TIMESERIES_URL=... go run ./cmd/migrate
// 已是最新时输出 applied=0 并正常退出。
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-ai-baseline/internal/config"
	"go-ai-baseline/internal/db"
	"go-ai-baseline/internal/iot"
	"go-ai-baseline/internal/migrate"
)

func main() {
	if err := run(); err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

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

	applied, err := migrate.RunBusiness(ctx, pool)
	if err != nil {
		return err
	}
	tsApplied, err := migrate.RunTimeseries(ctx, tsPool)
	if err != nil {
		return err
	}
	logger.Info("migrations finished", "businessApplied", applied, "timeseriesApplied", tsApplied)

	demoPassword := os.Getenv("APP_DEMO_PASSWORD")
	if err := iot.BootstrapAccounts(ctx, pool, os.Getenv("APP_ADMIN_USERNAME"), os.Getenv("APP_ADMIN_PASSWORD"), demoPassword); err != nil {
		return err
	}
	if demoPassword != "" {
		return seedDemo(ctx, pool, tsPool)
	}
	return nil
}
