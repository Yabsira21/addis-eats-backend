package main

import (
	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
)

type HealthData struct {
	Status string `json:"status" example:"ok"`
}

type HealthResponse struct {
	Data HealthData `json:"data"`
}

type DishListMeta struct {
	Page       int            `json:"page,omitempty" example:"1"`
	Limit      int            `json:"limit" example:"20"`
	Total      int            `json:"total,omitempty" example:"8"`
	Pages      int            `json:"pages,omitempty" example:"1"`
	NextCursor *string        `json:"next_cursor,omitempty"`
	Sort       string         `json:"sort" example:"name"`
	Filters    map[string]any `json:"filters"`
}

type DishListResponse struct {
	Data []menu.Dish  `json:"data"`
	Meta DishListMeta `json:"meta"`
}

type DishResponse struct {
	Data menu.Dish `json:"data"`
}

type OrderResponse struct {
	Data order.Order `json:"data"`
}

type OrderListResponse struct {
	Data []order.Order `json:"data"`
}

type MetricsResponse struct {
	Data map[string]routeMetric `json:"data"`
}

type ErrorDetail struct {
	Message string `json:"message" example:"resource not found"`
}

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ValidationErrorDetail struct {
	Message string            `json:"message" example:"the request was not valid"`
	Fields  map[string]string `json:"fields"`
}

type ValidationErrorResponse struct {
	Error ValidationErrorDetail `json:"error"`
}
