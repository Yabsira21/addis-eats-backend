package main

import (
	"net/http"
	"time"

	_ "github.com/Yabsira21/addis-eats-backend/docs"
	httpSwagger "github.com/swaggo/http-swagger"
)

// Middleware execution order (outermost -> innermost):
//  1. recoverPanic  - catches panics in any wrapper or handler below, logs & returns 500
//  2. requestID     - ensures every request/response has X-Request-Id in context & headers
//  3. logRequest    - logs method, path, real status, duration, and request id
//  4. secureHeaders - sets nosniff, DENY, and no-referrer before any response is written
//  5. enableCORS    - sets Vary: Origin, checks whitelist, short-circuits OPTIONS preflight (204)
//  6. recordMetrics - counts requests and duration per method/path for GET /v1/metrics
//  7. withTimeout   - cancels request context after 5 seconds
func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// system
	mux.HandleFunc("GET /v1/health", app.health)
	mux.HandleFunc("GET /v1/metrics", app.showMetrics)
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	// dishes
	mux.HandleFunc("GET /v1/dishes", app.listDishes)
	mux.HandleFunc("GET /v1/dishes/{id}", app.showDish)

	// orders
	mux.HandleFunc("POST /v1/orders", app.createOrder)
	mux.HandleFunc("GET /v1/orders/{id}", app.showOrder)
	mux.HandleFunc("GET /v1/orders", app.listOrders)
	mux.HandleFunc("PATCH /v1/orders/{id}", app.updateOrder)

	// catch-all JSON 404
	mux.HandleFunc("/", app.notFoundRoute)

	return chain(mux,
		app.recoverPanic,
		app.requestID,
		app.logRequest,
		app.secureHeaders,
		app.enableCORS,
		app.recordMetrics,
		withTimeout(5*time.Second),
	)
}
