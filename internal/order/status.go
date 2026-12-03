package order

import (
	"encoding/json"
	"errors"
)

var (
	ErrInvalidStatus     = errors.New("invalid order status")
	ErrInvalidTransition = errors.New("illegal order status transition")
)

type Status int

const (
	Placed Status = iota
	Accepted
	Cooking
	OnTheWay
	Delivered
	Cancelled
)

func (s Status) String() string {
	switch s {
	case Placed:
		return "placed"
	case Accepted:
		return "accepted"
	case Cooking:
		return "cooking"
	case OnTheWay:
		return "on_the_way"
	case Delivered:
		return "delivered"
	case Cancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

func (s Status) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

func ParseStatus(s string) (Status, error) {
	switch s {
	case "placed":
		return Placed, nil
	case "accepted":
		return Accepted, nil
	case "cooking":
		return Cooking, nil
	case "on_the_way":
		return OnTheWay, nil
	case "delivered":
		return Delivered, nil
	case "cancelled":
		return Cancelled, nil
	default:
		return 0, ErrInvalidStatus
	}
}

func CanTransition(from, to Status) bool {
	switch from {
	case Placed:
		return to == Accepted || to == Cancelled
	case Accepted:
		return to == Cooking || to == Cancelled
	case Cooking:
		return to == OnTheWay || to == Cancelled
	case OnTheWay:
		return to == Delivered
	case Delivered, Cancelled:
		return false
	default:
		return false
	}
}