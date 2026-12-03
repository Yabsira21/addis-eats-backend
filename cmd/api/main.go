package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
)

type application struct {
	logger  *log.Logger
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

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	app := &application{
		logger:  log.New(os.Stdout, "", log.LstdFlags),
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

	app.logger.Printf("starting server on %s", srv.Addr)
	app.logger.Fatal(srv.ListenAndServe())
}