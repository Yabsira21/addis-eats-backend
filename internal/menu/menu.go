package menu

import (
	"errors"
	"sort"
	"strings"
)

var (
	ErrNotFound      = errors.New("dish not found")
	ErrInvalidCursor = errors.New("invalid cursor")
)

type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	CostSantim  int    `json:"-"`
}

type Query struct {
	Fasting *bool
	Sort    string
}

func ValidSort(s string) bool {
	switch s {
	case "name", "price", "-price":
		return true
	default:
		return false
	}
}

type DishReader interface {
	All() ([]Dish, error)
	ByID(id string) (Dish, error)
	Filter(q Query) ([]Dish, error)
	Page(q Query, page, limit int) ([]Dish, int, error)
	CursorPage(q Query, after string, limit int) ([]Dish, string, error)
}

func ApplyQuery(dishes []Dish, q Query) []Dish {
	out := make([]Dish, 0, len(dishes))
	for _, d := range dishes {
		if q.Fasting != nil && d.IsFasting != *q.Fasting {
			continue
		}
		out = append(out, d)
	}

	switch q.Sort {
	case "price":
		sort.Slice(out, func(i, j int) bool {
			if out[i].PriceSantim == out[j].PriceSantim {
				return out[i].Name < out[j].Name
			}
			return out[i].PriceSantim < out[j].PriceSantim
		})
	case "-price":
		sort.Slice(out, func(i, j int) bool {
			if out[i].PriceSantim == out[j].PriceSantim {
				return out[i].Name < out[j].Name
			}
			return out[i].PriceSantim > out[j].PriceSantim
		})
	default:
		sort.Slice(out, func(i, j int) bool {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
	}

	return out
}