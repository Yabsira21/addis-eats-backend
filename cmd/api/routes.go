package main

import "net/http"

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// system
	mux.HandleFunc("GET /health", app.health)

	// menu
	mux.HandleFunc("GET /menu", app.listDishes)
	mux.HandleFunc("GET /menu/{id}", app.showDish)

	// orders
	mux.HandleFunc("POST /orders", app.createOrder)
	mux.HandleFunc("GET /orders/{id}", app.showOrder)
	mux.HandleFunc("GET /orders", app.listOrders)

	// catch-all JSON 404
	mux.HandleFunc("/", app.notFoundRoute)

	return mux
}