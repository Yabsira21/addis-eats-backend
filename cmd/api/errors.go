package main

import (
	"errors"
	"net/http"
	"runtime/debug"

	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"github.com/Yabsira21/addis-eats-backend/internal/validator"
)

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, envelope{
		"error": map[string]string{
			"message": message,
		},
	})
}

func (app *application) badRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, message)
}

func (app *application) notFound(w http.ResponseWriter, message string) {
	writeError(w, http.StatusNotFound, message)
}

func (app *application) conflict(w http.ResponseWriter, message string) {
	writeError(w, http.StatusConflict, message)
}

func (app *application) invalidCredentials(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid credentials")
}

func (app *application) invalidToken(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "invalid or missing authentication token")
}

func (app *application) forbidden(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "you do not have permission to access this resource")
}

func (app *application) failedValidation(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, envelope{
		"error": map[string]any{
			"message": "the request was not valid",
			"fields":  fields,
		},
	})
}

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	app.loggerFrom(r).Error("server error",
		"err", err,
		"method", r.Method,
		"path", r.URL.Path,
		"trace", string(debug.Stack()),
	)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (app *application) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *validator.Error
	switch {
	case errors.As(err, &vErr):
		app.failedValidation(w, vErr.Fields)
	case errors.Is(err, menu.ErrNotFound), errors.Is(err, order.ErrNotFound):
		app.notFound(w, "resource not found")
	case errors.Is(err, order.ErrInvalidTransition):
		app.conflict(w, "that transition is not allowed")
	default:
		app.serverError(w, r, err)
	}
}
