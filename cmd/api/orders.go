package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Yabsira21/addis-eats-backend/internal/delivery"
	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"github.com/Yabsira21/addis-eats-backend/internal/validator"
)

type orderItemRequest struct {
	DishID   string `json:"dish_id"`
	Quantity int    `json:"quantity"`
}

type createOrderRequest struct {
	Area  string             `json:"area"`
	Phone string             `json:"phone"`
	Items []orderItemRequest `json:"items"`
}

func (in *createOrderRequest) Normalize() {
	in.Area = strings.TrimSpace(in.Area)
	in.Phone = validator.NormalizePhone(in.Phone)
	for i := range in.Items {
		in.Items[i].DishID = strings.TrimSpace(in.Items[i].DishID)
	}
}

func (in createOrderRequest) Validate(v *validator.Validator) {
	v.Check(in.Area != "", "area", "must be provided")
	v.Check(validator.In(in.Area, delivery.ServedAreas...), "area", "must be a served delivery area")

	v.Check(in.Phone != "", "phone", "must be provided")
	v.Check(validator.Matches(in.Phone, validator.PhoneRx), "phone", "must be a valid TeleBirr number")

	v.Check(len(in.Items) > 0, "items", "must not be empty")
	v.Check(len(in.Items) <= 50, "items", "must not contain more than 50 items")

	dishIDs := make([]string, 0, len(in.Items))
	for i, item := range in.Items {
		v.Check(item.DishID != "", fmt.Sprintf("items[%d].dish_id", i), "must be provided")
		v.Check(item.Quantity >= 1 && item.Quantity <= 20, fmt.Sprintf("items[%d].quantity", i), "must be between 1 and 20")
		if item.DishID != "" {
			dishIDs = append(dishIDs, item.DishID)
		}
	}
	v.Check(validator.Unique(dishIDs), "items", "must not contain duplicate dishes")
}

type updateOrderRequest struct {
	Status *string `json:"status"`
}

func (in updateOrderRequest) Validate(v *validator.Validator) {
	v.Check(in.Status != nil, "status", "must be provided")
	if in.Status != nil {
		_, err := order.ParseStatus(*in.Status)
		v.Check(err == nil, "status", "must be a valid order status")
	}
}

// @Summary      List orders
// @Description  List all orders (Cache-Control: no-store).
// @Tags         orders
// @Produce      json
// @Success      200  {object}  OrderListResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /v1/orders [get]
func (app *application) listOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := app.orders.All()
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	app.ok(w, envelope{"data": orders})
}

// @Summary      Place an order
// @Description  Create a new order, normalize phone/area, validate items and quantities, and compute total in santim.
// @Tags         orders
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        body  body      createOrderRequest  true  "Order payload"
// @Success      201   {object}  OrderResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /v1/orders [post]
func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	// 1. PARSE
	var in createOrderRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	// 2. NORMALIZE & VALIDATE
	in.Normalize()
	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	// 3. ACT (resolve store references & enforce domain invariants)
	items := make([]order.Item, 0, len(in.Items))
	for i, reqItem := range in.Items {
		d, err := app.dishes.ByID(reqItem.DishID)
		switch {
		case errors.Is(err, menu.ErrNotFound):
			v.AddError(fmt.Sprintf("items[%d].dish_id", i), "unknown dish")
		case err != nil:
			app.handleError(w, r, err)
			return
		default:
			items = append(items, order.Item{
				DishID:      d.ID,
				Name:        d.Name,
				PriceSantim: d.PriceSantim,
				Quantity:    reqItem.Quantity,
			})
		}
	}
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	identity, ok := userFrom(r)
	if !ok {
		app.invalidToken(w)
		return
	}

	o, err := order.New(identity.UserID, in.Area, in.Phone, items)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	if _, err := o.TotalSantimCalc(); err != nil {
		app.handleError(w, r, err)
		return
	}

	if err := app.orders.Create(&o); err != nil {
		app.handleError(w, r, err)
		return
	}

	w.Header().Set("Location", "/v1/orders/"+o.ID)
	w.Header().Set("Cache-Control", "no-store")
	app.created(w, envelope{"data": o})
}

// @Summary      Get an order
// @Description  Get a single order by ID (Cache-Control: no-store).
// @Tags         orders
// @Produce      json
// @Param        id   path      string  true  "Order ID"
// @Success      200  {object}  OrderResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /v1/orders/{id} [get]
func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	id, err := readID(r)
	if err != nil {
		app.notFound(w, "order not found")
		return
	}

	o, err := app.orders.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	app.ok(w, envelope{"data": o})
}

// @Summary      Update order status
// @Description  Advance an order's status along the state machine.
// @Tags         orders
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id    path      string              true  "Order ID"
// @Param        body  body      updateOrderRequest  true  "Status update"
// @Success      200   {object}  OrderResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      409   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /v1/orders/{id} [patch]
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

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	status, _ := order.ParseStatus(*in.Status)
	o, err := app.orders.UpdateStatus(id, status)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	app.ok(w, envelope{"data": o})
}
