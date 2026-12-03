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

	limit, err := readInt(qs, "limit", 20)
	if err != nil || limit < 1 {
		app.badRequest(w, "limit must be a positive number")
		return
	}
	limit = min(limit, 100)

	q := menu.Query{
		Fasting: fastingPtr,
		Sort:    sortBy,
	}

	if qs.Has("after") {
		if qs.Has("page") {
			app.badRequest(w, "cannot combine page and after parameters")
			return
		}
		after := qs.Get("after")
		dishes, nextCursor, err := app.dishes.CursorPage(q, after, limit)
		if errors.Is(err, menu.ErrInvalidCursor) {
			app.badRequest(w, "unknown after cursor")
			return
		}
		if err != nil {
			app.serverError(w, err)
			return
		}

		meta := map[string]any{
			"limit":   limit,
			"sort":    sortBy,
			"filters": filters,
		}
		if nextCursor != "" {
			meta["next_cursor"] = nextCursor
		} else {
			meta["next_cursor"] = nil
		}

		writeCacheableJSON(w, r, 60, envelope{
			"data": dishes,
			"meta": meta,
		})
		return
	}

	page, err := readInt(qs, "page", 1)
	if err != nil || page < 1 {
		app.badRequest(w, "page must be a positive number")
		return
	}

	dishes, total, err := app.dishes.Page(q, page, limit)
	if err != nil {
		app.serverError(w, err)
		return
	}

	pages := 0
	if total > 0 {
		pages = (total + limit - 1) / limit
	}

	writeCacheableJSON(w, r, 60, envelope{
		"data": dishes,
		"meta": map[string]any{
			"page":    page,
			"limit":   limit,
			"total":   total,
			"pages":   pages,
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
		writeCacheableJSON(w, r, 60, envelope{"data": dish})
	}
}