package menu

import "errors"

var ErrNotFound = errors.New("dish not found")

type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	CostSantim  int    `json:"-"`
}

type DishReader interface {
	All() ([]Dish, error)
	ByID(id string) (Dish, error)
}
