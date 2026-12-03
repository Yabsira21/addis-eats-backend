package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRecoverPanic(t *testing.T) {
	var logBuf bytes.Buffer
	app := &application{logger: slog.New(slog.NewJSONHandler(&logBuf, nil))}

	boom := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]int
		m["nil_write"] = 1 // triggers nil-map panic
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	chain(boom, app.recoverPanic, app.requestID, app.logRequest).ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", rr.Code)
	}
	if rr.Header().Get("Connection") != "close" {
		t.Fatalf("expected Connection: close, got %q", rr.Header().Get("Connection"))
	}

	reqID := rr.Header().Get("X-Request-Id")
	if reqID == "" {
		t.Fatal("expected X-Request-Id header even on recovered panic")
	}
	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &rec); err != nil {
		t.Fatalf("log line is not valid JSON: %v (%s)", err, logBuf.String())
	}
	if rec["level"] != "ERROR" || rec["msg"] != "server error" {
		t.Fatalf("unexpected panic log record: %+v", rec)
	}
}

func TestTwoLinesShareRequestID(t *testing.T) {
	var logBuf bytes.Buffer
	app := &application{logger: slog.New(slog.NewJSONHandler(&logBuf, nil))}

	failing := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app.serverError(w, r, io.EOF)
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	chain(failing, app.recoverPanic, app.requestID, app.logRequest).ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", rr.Code)
	}
	reqID := rr.Header().Get("X-Request-Id")
	lines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log lines (error + request completed), got %d: %s", len(lines), logBuf.String())
	}
	for _, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("invalid JSON log line: %v", err)
		}
		if rec["request_id"] != reqID {
			t.Fatalf("expected shared request_id %q, got %v", reqID, rec["request_id"])
		}
	}
}

func TestLogRequestAndRequestID(t *testing.T) {
	var logBuf bytes.Buffer
	app := &application{logger: slog.New(slog.NewJSONHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo}))}

	notFound := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	h := chain(notFound, app.requestID, app.logRequest)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/missing", nil)
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rr.Code)
	}
	reqID := rr.Header().Get("X-Request-Id")
	if reqID == "" {
		t.Fatal("expected X-Request-Id response header")
	}

	var rec map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &rec); err != nil {
		t.Fatalf("invalid JSON log: %v", err)
	}
	if rec["status"] != float64(404) || rec["request_id"] != reqID {
		t.Fatalf("unexpected log record: %+v", rec)
	}
	if _, ok := rec["duration_ms"].(float64); !ok {
		t.Fatalf("expected numeric duration_ms, got %T", rec["duration_ms"])
	}

	// /v1/health should produce no Info log noise
	logBuf.Reset()
	okHealth := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	chain(okHealth, app.requestID, app.logRequest).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/health", nil))
	if logBuf.Len() != 0 {
		t.Fatalf("expected no Info log for /v1/health, got %s", logBuf.String())
	}
}

func TestSecureHeaders(t *testing.T) {
	app := &application{logger: slog.New(slog.NewJSONHandler(io.Discard, nil))}
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	app.secureHeaders(okHandler).ServeHTTP(rr, req)

	if got := rr.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options: got %q, want nosniff", got)
	}
	if got := rr.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options: got %q, want DENY", got)
	}
	if got := rr.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("Referrer-Policy: got %q, want no-referrer", got)
	}
}

func TestEnableCORS(t *testing.T) {
	app := &application{
		logger:  slog.New(slog.NewJSONHandler(io.Discard, nil)),
		origins: []string{"http://localhost:3000"},
	}

	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	h := app.enableCORS(next)

	// 1. Allowed origin
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	h.ServeHTTP(rr, req)
	if rr.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("expected allowed origin echoed, got %q", rr.Header().Get("Access-Control-Allow-Origin"))
	}
	if rr.Header().Get("Vary") != "Origin" {
		t.Fatalf("expected Vary: Origin, got %q", rr.Header().Get("Vary"))
	}

	// 2. Disallowed origin
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	h.ServeHTTP(rr, req)
	if got := rr.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty Access-Control-Allow-Origin for disallowed origin, got %q", got)
	}

	// 3. OPTIONS preflight for allowed origin short-circuits with 204
	called = false
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodOptions, "/v1/orders", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("preflight: got %d, want 204", rr.Code)
	}
	if called {
		t.Fatal("preflight should short-circuit without calling next handler")
	}
	if rr.Header().Get("Access-Control-Allow-Methods") == "" || rr.Header().Get("Access-Control-Allow-Headers") == "" {
		t.Fatal("preflight missing Allow-Methods or Allow-Headers")
	}
}

func TestTimeoutMiddleware(t *testing.T) {
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-time.After(200 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
		}
	})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/slow", nil)
	withTimeout(20*time.Millisecond)(slow).ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected context cancellation (503), got %d", rr.Code)
	}
}

func TestMetricsMiddlewareAndEndpoint(t *testing.T) {
	app := newTestApp()
	app.metrics = newMetricsStore()
	h := app.routes()

	// Hit /v1/health twice
	for range 2 {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("health: got %d", rr.Code)
		}
	}

	// Read /v1/metrics
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/metrics", nil)
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("metrics: got %d", rr.Code)
	}

	var resp struct {
		Data map[string]routeMetric `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Data["GET /v1/health"].Requests != 2 {
		t.Fatalf("expected 2 requests for GET /v1/health, got %+v", resp.Data["GET /v1/health"])
	}
}
