package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
)

// @title           Addis Eats API
// @version         1.0
// @description     Food delivery API for Addis Ababa. Enabled at /swagger/ because the API is public by design.
// @host            localhost:8080
// @BasePath        /

type application struct {
	logger  *slog.Logger
	dishes  menu.DishReader
	orders  order.Store
	origins []string
	metrics *metricsStore
}

func parseOrigins(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func newLogger(env string) *slog.Logger {
	var handler slog.Handler
	if env == "development" {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	return slog.New(handler)
}

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}

	logger := newLogger(env)

	app := &application{
		logger:  logger,
		dishes:  menu.NewMemoryStore(),
		orders:  order.NewMemoryStore(),
		origins: parseOrigins(os.Getenv("CORS_TRUSTED_ORIGINS")),
		metrics: newMetricsStore(),
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      app.routes(),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	app.logger.Info("starting server", "addr", srv.Addr, "env", env)
	if err := srv.ListenAndServe(); err != nil {
		app.logger.Error("server failed", "err", err)
		os.Exit(1)
	}
}
