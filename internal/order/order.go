package order

import (
	"errors"
	"log/slog"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/delivery"
	"github.com/Yabsira21/addis-eats-backend/internal/validator"
)

// Phone is a customer phone number that redacts itself in structured logs.
type Phone string

func (p Phone) LogValue() slog.Value {
	s := string(p)
	if len(s) < 2 {
		return slog.StringValue("****")
	}
	return slog.StringValue("********" + s[len(s)-2:])
}

var (
	ErrEmptyOrder = errors.New("order must contain at least one item")
	ErrNotFound   = errors.New("order not found")
	ErrBadTotal   = errors.New("order total cannot be negative")
)

type Item struct {
	DishID      string `json:"dish_id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	Quantity    int    `json:"quantity"`
}

type Order struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Area        string    `json:"area"`
	Phone       Phone     `json:"phone"`
	Items       []Item    `json:"items"`
	Status      Status    `json:"status"`
	TotalSantim int       `json:"total_santim"`
	PlacedAt    time.Time `json:"placed_at"`
}

// LogValue ensures logging an entire Order redacts Phone via Phone.LogValue.
func (o Order) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("id", o.ID),
		slog.String("user_id", o.UserID),
		slog.String("area", o.Area),
		slog.Any("phone", o.Phone),
		slog.String("status", o.Status.String()),
		slog.Int("total_santim", o.TotalSantim),
		slog.Int("items_count", len(o.Items)),
	)
}

// New constructs an Order and enforces the non-empty items invariant.
func New(userID, area, phone string, items []Item) (Order, error) {
	// Deliberately duplicated from request validation: non-HTTP callers (importers, jobs)
	// must also be prevented from constructing an empty order.
	if len(items) == 0 {
		return Order{}, &validator.Error{Fields: map[string]string{
			"items": "must not be empty",
		}}
	}

	return Order{
		UserID: userID,
		Area:   area,
		Phone:  Phone(phone),
		Items:  items,
		Status: Placed,
	}, nil
}

func (o *Order) TotalSantimCalc() (int, error) {
	if len(o.Items) == 0 {
		return 0, ErrEmptyOrder
	}

	subtotal := 0
	for _, item := range o.Items {
		subtotal += item.PriceSantim * item.Quantity
	}

	serviceFee := int(float64(subtotal) * 0.05)

	deliveryFee := 0
	if subtotal < 50000 {
		fee, err := delivery.FeeSantim(o.Area)
		if err != nil {
			return 0, err
		}
		deliveryFee = fee
	}

	total := subtotal + serviceFee + deliveryFee
	if total < 0 {
		return 0, ErrBadTotal
	}

	o.TotalSantim = total
	return o.TotalSantim, nil
}
