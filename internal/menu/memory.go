package menu

import "sync"

type MemoryStore struct {
	mu     sync.RWMutex
	dishes []Dish
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		dishes: []Dish{
			{ID: "d1", Name: "Doro Wat", PriceSantim: 18500, IsFasting: false, CostSantim: 12000},
			{ID: "d2", Name: "Shiro", PriceSantim: 12000, IsFasting: true, CostSantim: 6000},
			{ID: "d3", Name: "Tibs", PriceSantim: 24000, IsFasting: false, CostSantim: 15000},
			{ID: "d4", Name: "Injera Basket", PriceSantim: 4500, IsFasting: true, CostSantim: 2000},
			{ID: "d5", Name: "Misir Wot", PriceSantim: 11000, IsFasting: true, CostSantim: 5500},
			{ID: "d6", Name: "Gomen", PriceSantim: 9500, IsFasting: true, CostSantim: 4000},
			{ID: "d7", Name: "Kitfo", PriceSantim: 26000, IsFasting: false, CostSantim: 17000},
			{ID: "d8", Name: "Bayeinetu", PriceSantim: 16000, IsFasting: true, CostSantim: 9000},
		},
	}
}

func (s *MemoryStore) All() ([]Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Dish, len(s.dishes))
	copy(out, s.dishes)
	return out, nil
}

func (s *MemoryStore) ByID(id string) (Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, d := range s.dishes {
		if d.ID == id {
			return d, nil
		}
	}
	return Dish{}, ErrNotFound
}

func (s *MemoryStore) Filter(q Query) ([]Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return ApplyQuery(s.dishes, q), nil
}

func (s *MemoryStore) Page(q Query, page, limit int) ([]Dish, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	filtered := ApplyQuery(s.dishes, q)
	total := len(filtered)
	offset := (page - 1) * limit
	if offset >= total {
		return []Dish{}, total, nil
	}

	end := min(offset+limit, total)
	out := make([]Dish, end-offset)
	copy(out, filtered[offset:end])
	return out, total, nil
}

func (s *MemoryStore) CursorPage(q Query, after string, limit int) ([]Dish, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	filtered := ApplyQuery(s.dishes, q)
	start := 0
	if after != "" {
		found := false
		for i, d := range filtered {
			if d.ID == after {
				start = i + 1
				found = true
				break
			}
		}
		if !found {
			return nil, "", ErrInvalidCursor
		}
	}

	if start >= len(filtered) {
		return []Dish{}, "", nil
	}

	end := min(start+limit, len(filtered))
	out := make([]Dish, end-start)
	copy(out, filtered[start:end])

	nextCursor := ""
	if end < len(filtered) && len(out) > 0 {
		nextCursor = out[len(out)-1].ID
	}
	return out, nextCursor, nil
}