package user

import (
	"sync"

	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"golang.org/x/crypto/bcrypt"
)

type MemoryStore struct {
	mu      sync.RWMutex
	byID    map[string]User
	byPhone map[string]User
}

func mustHash(pw string) []byte {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return h
}

// NewMemoryStore seeds three users (Almaz the customer, Dawit the courier, Kategna the restaurant).
func NewMemoryStore() *MemoryStore {
	users := []User{
		{
			ID:           "u-1",
			Name:         "Almaz",
			Phone:        order.Phone("0911223344"),
			Role:         RoleCustomer,
			PasswordHash: mustHash("password123"),
		},
		{
			ID:           "u-2",
			Name:         "Dawit",
			Phone:        order.Phone("0922334455"),
			Role:         RoleCourier,
			PasswordHash: mustHash("password123"),
		},
		{
			ID:           "u-3",
			Name:         "Kategna",
			Phone:        order.Phone("0933445566"),
			Role:         RoleRestaurant,
			PasswordHash: mustHash("password123"),
		},
	}

	byID := make(map[string]User, len(users))
	byPhone := make(map[string]User, len(users))
	for _, u := range users {
		byID[u.ID] = u
		byPhone[string(u.Phone)] = u
	}

	return &MemoryStore{
		byID:    byID,
		byPhone: byPhone,
	}
}

func (s *MemoryStore) ByPhone(phone string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.byPhone[phone]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *MemoryStore) ByID(id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
