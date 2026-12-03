package order

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type Store interface {
	Create(o *Order) error
}

type MemoryStore struct {
	mu     sync.RWMutex
	orders map[string]*Order
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		orders: make(map[string]*Order),
	}
}

func newOrderID() (string, error) {
	b := make([]byte, 2)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("o-%s", hex.EncodeToString(b)), nil
}

func (s *MemoryStore) Create(o *Order) error {
	id, err := newOrderID()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	o.ID = id
	o.PlacedAt = time.Now().UTC()
	s.orders[o.ID] = o
	return nil
}