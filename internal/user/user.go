package user

import (
	"errors"

	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"golang.org/x/crypto/bcrypt"
)

var ErrNotFound = errors.New("user not found")

type Role string

const (
	RoleCustomer   Role = "customer"
	RoleCourier    Role = "courier"
	RoleRestaurant Role = "restaurant"
)

type User struct {
	ID           string      `json:"id"`
	Name         string      `json:"name,omitempty"`
	Phone        order.Phone `json:"-"`
	Role         Role        `json:"role"`
	PasswordHash []byte      `json:"-"`
}

func (u User) PasswordMatches(plaintext string) bool {
	return bcrypt.CompareHashAndPassword(u.PasswordHash, []byte(plaintext)) == nil
}

// DummyHash is compared on the unknown-user login path so timing matches a wrong password.
var DummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)

type Store interface {
	ByPhone(phone string) (User, error)
	ByID(id string) (User, error)
}
