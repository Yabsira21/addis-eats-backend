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
	ByID(id string) (Order, error)
	All() ([]Order, error)
	UpdateStatus(id string, status Status) (Order, error)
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

func (s *MemoryStore) ByID(id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	o, ok := s.orders[id]
	if !ok || o == nil {
		return Order{}, ErrNotFound
	}
	return *o, nil
}

func (s *MemoryStore) All() ([]Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		if o != nil {
			out = append(out, *o)
		}
	}
	return out, nil
}

func (s *MemoryStore) UpdateStatus(id string, status Status) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	o, ok := s.orders[id]
	if !ok || o == nil {
		return Order{}, ErrNotFound
	}
	if !CanTransition(o.Status, status) {
		return Order{}, ErrInvalidTransition
	}
	o.Status = status
	return *o, nil
}