package config

import (
	"strings"

	"os"
)

// Config 是进程级配置，全部来自环境变量并带本地开发默认值。
type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	TimeseriesURL string
	CORSOrigins   []string
	LogLevel      string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:      getenv("APP_HTTP_ADDR", ":8080"),
		DatabaseURL:   getenv("APP_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/app?sslmode=disable"),
		TimeseriesURL: getenv("APP_TIMESERIES_URL", "postgres://postgres:postgres@localhost:5432/app_timeseries?sslmode=disable"),
		LogLevel:      getenv("APP_LOG_LEVEL", "info"),
	}
	for _, origin := range strings.Split(getenv("APP_CORS_ORIGINS", "http://localhost:5173"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			cfg.CORSOrigins = append(cfg.CORSOrigins, origin)
		}
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
