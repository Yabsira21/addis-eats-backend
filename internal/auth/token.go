package auth

import (
	"errors"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/user"
	"github.com/golang-jwt/jwt/v5"
)

const (
	Issuer         = "addis-eats-api"
	Audience       = "addis-eats-clients"
	AccessTokenTTL = 15 * time.Minute
)

var ErrInvalidToken = errors.New("invalid or expired token")

type Identity struct {
	UserID string
	Role   user.Role
}

type Service struct {
	secret []byte
}

func NewService(secret string) *Service {
	return &Service{secret: []byte(secret)}
}

func (s *Service) NewAccessToken(u user.User) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":  u.ID,
		"role": string(u.Role),
		"iss":  Issuer,
		"aud":  Audience,
		"iat":  now.Unix(),
		"exp":  now.Add(AccessTokenTTL).Unix(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(s.secret)
}

func (s *Service) Verify(raw string) (Identity, error) {
	tok, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
		return s.secret, nil
	},
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !tok.Valid {
		return Identity{}, ErrInvalidToken
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return Identity{}, ErrInvalidToken
	}

	sub, ok := claims["sub"].(string)
	if !ok || sub == "" {
		return Identity{}, ErrInvalidToken
	}
	roleStr, ok := claims["role"].(string)
	if !ok || roleStr == "" {
		return Identity{}, ErrInvalidToken
	}

	return Identity{
		UserID: sub,
		Role:   user.Role(roleStr),
	}, nil
}
