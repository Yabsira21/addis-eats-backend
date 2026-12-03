package main

import (
	"errors"
	"net/http"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
)

func (app *application) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{
			"status": "ok",
		},
	})
}

func (app *application) notFoundRoute(w http.ResponseWriter, r *http.Request) {
	app.notFound(w, "the requested resource was not found")
}

func (app *application) listDishes(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()

	var fastingPtr *bool
	filters := map[string]any{}
	if qs.Has("fasting") {
		f, ok := readBool(qs, "fasting")
		if !ok {
			app.badRequest(w, "fasting must be true or false")
			return
		}
		fastingPtr = &f
		filters["fasting"] = f
	}

	sortBy := readString(qs, "sort", "name")
	if !menu.ValidSort(sortBy) {
		app.badRequest(w, "unknown sort: "+sortBy)
		return
	}

	dishes, err := app.dishes.Filter(menu.Query{
		Fasting: fastingPtr,
		Sort:    sortBy,
	})
	if err != nil {
		app.serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, envelope{
		"data": dishes,
		"meta": map[string]any{
			"count":   len(dishes),
			"sort":    sortBy,
			"filters": filters,
		},
	})
}

func (app *application) showDish(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "dish not found")
		return
	}

	dish, err := app.dishes.ByID(id)
	switch {
	case errors.Is(err, menu.ErrNotFound):
		app.notFound(w, "dish not found")
	case err != nil:
		app.serverError(w, err)
	default:
		writeJSON(w, http.StatusOK, envelope{"data": dish})
	}
}