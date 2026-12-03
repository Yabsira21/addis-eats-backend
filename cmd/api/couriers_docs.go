package main

// Design-only OpenAPI documentation for /v1/couriers (Homework 3, Day 60).
// Handlers will be implemented on Day 64.

type Courier struct {
	ID        string `json:"id" example:"c-1a2b"`
	Name      string `json:"name" example:"Abebe Bikila"`
	Phone     string `json:"phone" example:"0911000111"`
	Zone      string `json:"zone" example:"Bole"`
	Available bool   `json:"available" example:"true"`
}

type CreateCourierRequest struct {
	Name  string `json:"name" example:"Abebe Bikila"`
	Phone string `json:"phone" example:"+251911000111"`
	Zone  string `json:"zone" example:"Bole"`
}

type UpdateCourierRequest struct {
	Zone      *string `json:"zone,omitempty" example:"Piassa"`
	Available *bool   `json:"available,omitempty" example:"false"`
}

type CourierListMeta struct {
	Page  int `json:"page" example:"1"`
	Limit int `json:"limit" example:"20"`
	Total int `json:"total" example:"1"`
	Pages int `json:"pages" example:"1"`
}

type CourierListResponse struct {
	Data []Courier       `json:"data"`
	Meta CourierListMeta `json:"meta"`
}

type CourierResponse struct {
	Data Courier `json:"data"`
}

// @Summary      List couriers (Planned Day 64)
// @Description  List couriers with optional availability and zone filters, paginated with offset/limit.
// @Tags         couriers
// @Produce      json
// @Param        available  query     bool    false  "Filter by availability"
// @Param        zone       query     string  false  "Filter by delivery zone (Bole, Kazanchis, Piassa, Megenagna)"
// @Param        page       query     int     false  "Page number"  default(1)
// @Param        limit      query     int     false  "Page size (max 100)"  default(20)
// @Success      200        {object}  CourierListResponse
// @Failure      400        {object}  ErrorResponse
// @Failure      422        {object}  ValidationErrorResponse
// @Router       /v1/couriers [get]
func docListCouriers() {}

// @Summary      Register a courier (Planned Day 64)
// @Description  Create a new courier assigned to a served delivery zone.
// @Tags         couriers
// @Accept       json
// @Produce      json
// @Param        body  body      CreateCourierRequest  true  "Courier payload"
// @Success      201   {object}  CourierResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Router       /v1/couriers [post]
func docCreateCourier() {}

// @Summary      Update a courier (Planned Day 64)
// @Description  Partially update a courier's zone or availability status.
// @Tags         couriers
// @Accept       json
// @Produce      json
// @Param        id    path      string                true  "Courier ID"
// @Param        body  body      UpdateCourierRequest  true  "Fields to update"
// @Success      200   {object}  CourierResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      404   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Router       /v1/couriers/{id} [patch]
func docUpdateCourier() {}
