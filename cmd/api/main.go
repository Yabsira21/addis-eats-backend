package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
)

type application struct {
	logger *log.Logger
	dishes menu.DishReader
	orders order.Store
}

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	app := &application{
		logger: log.New(os.Stdout, "", log.LstdFlags),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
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