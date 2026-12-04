package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/auth"
)

type middleware func(http.Handler) http.Handler

func chain(h http.Handler, m ...middleware) http.Handler {
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	return h
}

type contextKey string

const (
	requestIDKey contextKey = "requestID"
	loggerKey    contextKey = "logger"
	userKey      contextKey = "user"
)

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func sanitizeRequestID(raw string) string {
	var b strings.Builder
	for _, c := range raw {
		if isIDChar(c) {
			b.WriteRune(c)
			if b.Len() >= 64 {
				break
			}
		}
	}
	return b.String()
}

func requestIDFrom(r *http.Request) string {
	id, ok := r.Context().Value(requestIDKey).(string)
	if !ok || id == "" {
		return "unknown"
	}
	return id
}

func (app *application) loggerFrom(r *http.Request) *slog.Logger {
	if l, ok := r.Context().Value(loggerKey).(*slog.Logger); ok && l != nil {
		return l
	}
	if app.logger != nil {
		return app.logger
	}
	return slog.Default()
}

func (app *application) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				w.Header().Set("Connection", "close")
				app.serverError(w, r, fmt.Errorf("panic: %v", rec))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (app *application) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := sanitizeRequestID(r.Header.Get("X-Request-Id"))
		if id == "" {
			id = newRequestID()
		}
		w.Header().Set("X-Request-Id", id)

		base := app.logger
		if base == nil {
			base = slog.Default()
		}
		reqLogger := base.With("request_id", id)

		ctx := context.WithValue(r.Context(), requestIDKey, id)
		ctx = context.WithValue(ctx, loggerKey, reqLogger)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status  int
	written int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.written += n
	return n, err
}

func (app *application) logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)

		durationMs := time.Since(start).Milliseconds()
		l := app.loggerFrom(r)
		if r.URL.Path == "/v1/health" {
			l.Debug("request completed",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration_ms", durationMs,
				"bytes", sw.written,
			)
			return
		}
		l.Info("request completed",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", durationMs,
			"bytes", sw.written,
		)
	})
}

func (app *application) secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (app *application) enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")

		origin := r.Header.Get("Origin")
		if origin != "" && slices.Contains(app.origins, origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

func withTimeout(d time.Duration) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type routeMetric struct {
	Requests        int64 `json:"requests"`
	TotalDurationMs int64 `json:"total_duration_ms"`
}

type metricsStore struct {
	mu     sync.Mutex
	routes map[string]routeMetric
}

func newMetricsStore() *metricsStore {
	return &metricsStore{routes: make(map[string]routeMetric)}
}

func (m *metricsStore) record(method, path string, d time.Duration) {
	if m == nil {
		return
	}
	key := method + " " + path
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.routes[key]
	cur.Requests++
	cur.TotalDurationMs += d.Milliseconds()
	m.routes[key] = cur
}

func (m *metricsStore) snapshot() map[string]routeMetric {
	if m == nil {
		return map[string]routeMetric{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]routeMetric, len(m.routes))
	for k, v := range m.routes {
		out[k] = v
	}
	return out
}

func (app *application) recordMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		app.metrics.record(r.Method, r.URL.Path, time.Since(start))
	})
}

// @Summary      Request metrics
// @Description  Returns request count and total duration in ms per method and path.
// @Tags         system
// @Produce      json
// @Success      200  {object}  MetricsResponse
// @Router       /v1/metrics [get]
func userFrom(r *http.Request) (auth.Identity, bool) {
	id, ok := r.Context().Value(userKey).(auth.Identity)
	return id, ok
}

func (app *application) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Authorization")

		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || raw == "" {
			app.invalidToken(w)
			return
		}

		id, err := app.auth.Verify(raw)
		if err != nil {
			app.invalidToken(w)
			return
		}

		reqLogger := app.loggerFrom(r).With("user_id", id.UserID)
		ctx := context.WithValue(r.Context(), userKey, id)
		ctx = context.WithValue(ctx, loggerKey, reqLogger)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (app *application) showMetrics(w http.ResponseWriter, r *http.Request) {
	app.ok(w, envelope{"data": app.metrics.snapshot()})
}
