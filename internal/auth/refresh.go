package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

const RefreshTokenTTL = 7 * 24 * time.Hour

var ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")

type RefreshToken struct {
	Hash      string
	UserID    string
	ExpiresAt time.Time
}

type RefreshStore interface {
	Issue(userID string) (string, error)
	Lookup(raw string) (RefreshToken, error)
	Delete(hash string)
	DeleteByRaw(raw string)
}

type MemoryRefreshStore struct {
	mu     sync.RWMutex
	tokens map[string]RefreshToken
}

func NewMemoryRefreshStore() *MemoryRefreshStore {
	return &MemoryRefreshStore{
		tokens: make(map[string]RefreshToken),
	}
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *MemoryRefreshStore) Issue(userID string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := "rt_" + hex.EncodeToString(b)
	hash := hashToken(raw)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.tokens[hash] = RefreshToken{
		Hash:      hash,
		UserID:    userID,
		ExpiresAt: time.Now().Add(RefreshTokenTTL),
	}
	return raw, nil
}

func (s *MemoryRefreshStore) Lookup(raw string) (RefreshToken, error) {
	hash := hashToken(raw)

	s.mu.RLock()
	defer s.mu.RUnlock()

	rt, ok := s.tokens[hash]
	if !ok || rt.ExpiresAt.Before(time.Now()) {
		return RefreshToken{}, ErrInvalidRefreshToken
	}
	return rt, nil
}

func (s *MemoryRefreshStore) Delete(hash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, hash)
}

func (s *MemoryRefreshStore) DeleteByRaw(raw string) {
	s.Delete(hashToken(raw))
}
