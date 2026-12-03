package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Yabsira21/addis-eats-backend/internal/delivery"
	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
)

type createOrderRequest struct {
	Area    string   `json:"area"`
	Phone   string   `json:"phone"`
	DishIDs []string `json:"dish_ids"`
}

type updateOrderRequest struct {
	Status *string `json:"status"`
}

func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := app.orders.All()
	if err != nil {
		app.serverError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": orders})
}

func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	var in createOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	if len(in.DishIDs) == 0 {
		app.badRequest(w, "dish_ids must not be empty")
		return
	}

	items := make([]menu.Dish, 0, len(in.DishIDs))
	for _, id := range in.DishIDs {
		d, err := app.dishes.ByID(id)
		switch {
		case errors.Is(err, menu.ErrNotFound):
			app.badRequest(w, "unknown dish "+id)
			return
		case err != nil:
			app.serverError(w, err)
			return
		default:
			items = append(items, d)
		}
	}

	o := order.New(in.Area, in.Phone, items)
	if _, err := o.TotalSantimCalc(); err != nil {
		if errors.Is(err, delivery.ErrUnservedArea) || errors.Is(err, order.ErrEmptyOrder) {
			app.badRequest(w, err.Error())
			return
		}
		app.serverError(w, err)
		return
	}

	if err := app.orders.Create(&o); err != nil {
		app.serverError(w, err)
		return
	}

	w.Header().Set("Location", "/v1/orders/"+o.ID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, envelope{"data": o})
}

func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "order not found")
		return
	}

	o, err := app.orders.ByID(id)
	switch {
	case errors.Is(err, order.ErrNotFound):
		app.notFound(w, "order not found")
	case err != nil:
		app.serverError(w, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, envelope{"data": o})
	}
}

func (app *application) updateOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "order not found")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	var in updateOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	if in.Status == nil {
		app.badRequest(w, "status is required")
		return
	}

	status, err := order.ParseStatus(*in.Status)
	if err != nil {
		app.badRequest(w, "invalid status: "+*in.Status)
		return
	}

	o, err := app.orders.UpdateStatus(id, status)
	switch {
	case errors.Is(err, order.ErrNotFound):
		app.notFound(w, "order not found")
	case errors.Is(err, order.ErrInvalidTransition):
		app.conflict(w, "illegal status transition")
	case err != nil:
		app.serverError(w, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, envelope{"data": o})
	}
}