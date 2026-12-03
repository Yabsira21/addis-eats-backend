package main

import (
	"errors"
	"net/http"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/validator"
)

// @Summary      Health check
// @Description  Service liveness check.
// @Tags         system
// @Produce      json
// @Success      200  {object}  HealthResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /v1/health [get]
func (app *application) health(w http.ResponseWriter, r *http.Request) {
	app.ok(w, envelope{
		"data": map[string]string{
			"status": "ok",
		},
	})
}

func (app *application) notFoundRoute(w http.ResponseWriter, r *http.Request) {
	app.notFound(w, "the requested resource was not found")
}

// @Summary      List dishes
// @Description  Returns a paginated list of dishes with optional fasting filter, sort, and offset or cursor pagination.
// @Tags         dishes
// @Produce      json
// @Param        fasting  query     bool    false  "Filter by fasting status"
// @Param        sort     query     string  false  "Sort order (name, price, -price)"  default(name)
// @Param        page     query     int     false  "Page number (offset mode)"        default(1)
// @Param        limit    query     int     false  "Page size (max 100)"              default(20)
// @Param        after    query     string  false  "Cursor dish ID (cursor mode)"
// @Success      200      {object}  DishListResponse
// @Success      304      "Not Modified"
// @Failure      400      {object}  ErrorResponse
// @Failure      422      {object}  ValidationErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /v1/dishes [get]
func (app *application) listDishes(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()

	// 1. PARSE query parameters (syntax errors -> 400)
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

	limit, err := readInt(qs, "limit", 20)
	if err != nil {
		app.badRequest(w, "limit must be an integer")
		return
	}

	page, err := readInt(qs, "page", 1)
	if err != nil {
		app.badRequest(w, "page must be an integer")
		return
	}

	// 2. VALIDATE query parameter values (rule failures -> 422)
	v := validator.New()
	v.Check(validator.In(sortBy, "name", "price", "-price"), "sort", "must be one of name, price, -price")
	v.Check(limit >= 1, "limit", "must be at least 1")
	if qs.Has("after") {
		if qs.Has("page") {
			v.AddError("after", "cannot be combined with page")
		}
	} else {
		v.Check(page >= 1, "page", "must be at least 1")
	}
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	limit = min(limit, 100)
	q := menu.Query{
		Fasting: fastingPtr,
		Sort:    sortBy,
	}

	// 3. ACT
	if qs.Has("after") {
		after := qs.Get("after")
		dishes, nextCursor, err := app.dishes.CursorPage(q, after, limit)
		if errors.Is(err, menu.ErrInvalidCursor) {
			app.failedValidation(w, map[string]string{"after": "unknown cursor"})
			return
		}
		if err != nil {
			app.handleError(w, r, err)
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

	dishes, total, err := app.dishes.Page(q, page, limit)
	if err != nil {
		app.handleError(w, r, err)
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

// @Summary      Get a dish
// @Description  Get a single dish by ID with Cache-Control and ETag support.
// @Tags         dishes
// @Produce      json
// @Param        id   path      string  true  "Dish ID"
// @Success      200  {object}  DishResponse
// @Success      304  "Not Modified"
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /v1/dishes/{id} [get]
func (app *application) showDish(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "dish not found")
		return
	}

	dish, err := app.dishes.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	writeCacheableJSON(w, r, 60, envelope{"data": dish})
}
