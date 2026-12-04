package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Yabsira21/addis-eats-backend/internal/auth"
	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"github.com/Yabsira21/addis-eats-backend/internal/user"
	"github.com/golang-jwt/jwt/v5"
)

func TestLoginRefreshLogoutAndRequireAuth(t *testing.T) {
	var logBuf bytes.Buffer
	app := &application{
		logger: slog.New(slog.NewJSONHandler(&logBuf, nil)),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
		users:  user.NewMemoryStore(),
		auth:   auth.NewService("test-secret-32-bytes-minimum-1234"),
		tokens: auth.NewMemoryRefreshStore(),
	}
	h := app.routes()

	// 1. Unknown phone and wrong password produce identical 401 status and body
	reqUnknown := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewBufferString(`{"phone":"0999887766","password":"password123"}`))
	recUnknown := httptest.NewRecorder()
	h.ServeHTTP(recUnknown, reqUnknown)

	reqWrongPW := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewBufferString(`{"phone":"0911223344","password":"wrong-password"}`))
	recWrongPW := httptest.NewRecorder()
	h.ServeHTTP(recWrongPW, reqWrongPW)

	if recUnknown.Code != http.StatusUnauthorized || recWrongPW.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for both, got unknown=%d wrongPW=%d", recUnknown.Code, recWrongPW.Code)
	}
	if recUnknown.Body.String() != recWrongPW.Body.String() {
		t.Fatalf("unknown phone and wrong password bodies differ: %s vs %s", recUnknown.Body.String(), recWrongPW.Body.String())
	}

	// 2. Successful login with +251 normalization
	reqLogin := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewBufferString(`{"phone":"+251911223344","password":"password123"}`))
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, reqLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login: expected 200, got %d: %s", recLogin.Code, recLogin.Body.String())
	}
	if cc := recLogin.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("login: expected Cache-Control no-store, got %q", cc)
	}

	var loginResp struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			TokenType    string `json:"token_type"`
			ExpiresIn    int    `json:"expires_in"`
			RefreshToken string `json:"refresh_token"`
			User         struct {
				ID   string `json:"id"`
				Role string `json:"role"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recLogin.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp.Data.AccessToken == "" || loginResp.Data.RefreshToken == "" || loginResp.Data.TokenType != "Bearer" || loginResp.Data.ExpiresIn != 900 {
		t.Fatalf("unexpected login response: %+v", loginResp.Data)
	}

	// 3. Refresh rotates the token; reusing the old one fails with 401
	refreshBody, _ := json.Marshal(map[string]string{"refresh_token": loginResp.Data.RefreshToken})
	reqRefresh := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", bytes.NewReader(refreshBody))
	recRefresh := httptest.NewRecorder()
	h.ServeHTTP(recRefresh, reqRefresh)
	if recRefresh.Code != http.StatusOK {
		t.Fatalf("refresh: expected 200, got %d: %s", recRefresh.Code, recRefresh.Body.String())
	}

	reqReuse := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", bytes.NewReader(refreshBody))
	recReuse := httptest.NewRecorder()
	h.ServeHTTP(recReuse, reqReuse)
	if recReuse.Code != http.StatusUnauthorized {
		t.Fatalf("reusing rotated refresh token: expected 401, got %d", recReuse.Code)
	}

	var refreshResp struct {
		Data struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recRefresh.Body.Bytes(), &refreshResp); err != nil {
		t.Fatal(err)
	}

	// 4. Logout revokes the new refresh token
	logoutBody, _ := json.Marshal(map[string]string{"refresh_token": refreshResp.Data.RefreshToken})
	reqLogout := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", bytes.NewReader(logoutBody))
	recLogout := httptest.NewRecorder()
	h.ServeHTTP(recLogout, reqLogout)
	if recLogout.Code != http.StatusOK {
		t.Fatalf("logout: expected 200, got %d", recLogout.Code)
	}
	reqAfterLogout := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", bytes.NewReader(logoutBody))
	recAfterLogout := httptest.NewRecorder()
	h.ServeHTTP(recAfterLogout, reqAfterLogout)
	if recAfterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: expected 401, got %d", recAfterLogout.Code)
	}

	// 5. Protected route checks: missing, rubbish, wrong secret, tampered payload, expired, alg:none -> all identical 401
	wrongSecretTok, _ := auth.NewService("wrong-secret").NewAccessToken(user.User{ID: "u-1", Role: user.RoleCustomer})
	expiredTok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "u-1", "role": "customer", "iss": auth.Issuer, "aud": auth.Audience,
		"iat": time.Now().Add(-time.Hour).Unix(), "exp": time.Now().Add(-time.Minute).Unix(),
	}).SignedString([]byte("test-secret-32-bytes-minimum-1234"))

	// Tamper one payload byte of valid token
	parts := strings.Split(refreshResp.Data.AccessToken, ".")
	payloadBytes, _ := base64.RawURLEncoding.DecodeString(parts[1])
	payloadBytes[1] ^= 0x01
	tamperedTok := parts[0] + "." + base64.RawURLEncoding.EncodeToString(payloadBytes) + "." + parts[2]

	// alg:none token
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	noneTok := noneHeader + "." + parts[1] + "."

	orderBody := `{"area":"Bole","phone":"0911223344","items":[{"dish_id":"d1","quantity":1}]}`
	for name, authHeader := range map[string]string{
		"missing":      "",
		"rubbish":      "Bearer not.a.jwt",
		"wrong_secret": "Bearer " + wrongSecretTok,
		"expired":      "Bearer " + expiredTok,
		"tampered":     "Bearer " + tamperedTok,
		"alg_none":     "Bearer " + noneTok,
	} {
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(orderBody))
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s: expected 401, got %d: %s", name, rec.Code, rec.Body.String())
		}
	}

	// 6. Valid token creates order with user_id from token and sets Vary: Authorization
	reqOrder := httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(orderBody))
	reqOrder.Header.Set("Authorization", "Bearer "+refreshResp.Data.AccessToken)
	recOrder := httptest.NewRecorder()
	h.ServeHTTP(recOrder, reqOrder)
	if recOrder.Code != http.StatusCreated {
		t.Fatalf("valid token order: expected 201, got %d: %s", recOrder.Code, recOrder.Body.String())
	}
	if !strings.Contains(strings.Join(recOrder.Header().Values("Vary"), ","), "Authorization") {
		t.Fatalf("expected Vary: Authorization header, got %v", recOrder.Header().Values("Vary"))
	}
	var orderResp struct {
		Data struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recOrder.Body.Bytes(), &orderResp); err != nil {
		t.Fatal(err)
	}
	if orderResp.Data.UserID != "u-1" {
		t.Fatalf("expected order user_id u-1 from token, got %q", orderResp.Data.UserID)
	}

	// 7. GET /v1/dishes still works with no token at all
	reqDishes := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	recDishes := httptest.NewRecorder()
	h.ServeHTTP(recDishes, reqDishes)
	if recDishes.Code != http.StatusOK {
		t.Fatalf("GET /v1/dishes without token: expected 200, got %d", recDishes.Code)
	}

	// 8. Ensure no token, password, or full phone number leaked into logs
	logs := logBuf.String()
	for _, secret := range []string{"password123", "wrong-password", loginResp.Data.AccessToken, loginResp.Data.RefreshToken, "0911223344", "0999887766"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("sensitive value %q leaked into logs: %s", secret, logs)
		}
	}
}
