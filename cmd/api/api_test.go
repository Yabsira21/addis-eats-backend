package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Yabsira21/addis-eats-backend/internal/auth"
	"github.com/Yabsira21/addis-eats-backend/internal/menu"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"github.com/Yabsira21/addis-eats-backend/internal/user"
)

type largeDishStore struct {
	dishes []menu.Dish
}

func newLargeDishStore(n int) *largeDishStore {
	dishes := make([]menu.Dish, n)
	for i := range n {
		dishes[i] = menu.Dish{
			ID:          fmt.Sprintf("d%03d", i+1),
			Name:        fmt.Sprintf("Dish %03d", i+1),
			PriceSantim: 10000 + i*100,
			IsFasting:   i%2 == 0,
		}
	}
	return &largeDishStore{dishes: dishes}
}

func (s *largeDishStore) All() ([]menu.Dish, error) { return s.dishes, nil }
func (s *largeDishStore) ByID(id string) (menu.Dish, error) {
	for _, d := range s.dishes {
		if d.ID == id {
			return d, nil
		}
	}
	return menu.Dish{}, menu.ErrNotFound
}
func (s *largeDishStore) Filter(q menu.Query) ([]menu.Dish, error) {
	return menu.ApplyQuery(s.dishes, q), nil
}
func (s *largeDishStore) Page(q menu.Query, page, limit int) ([]menu.Dish, int, error) {
	filtered := menu.ApplyQuery(s.dishes, q)
	total := len(filtered)
	offset := (page - 1) * limit
	if offset >= total {
		return []menu.Dish{}, total, nil
	}
	end := min(offset+limit, total)
	return filtered[offset:end], total, nil
}
func (s *largeDishStore) CursorPage(q menu.Query, after string, limit int) ([]menu.Dish, string, error) {
	filtered := menu.ApplyQuery(s.dishes, q)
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
			return nil, "", menu.ErrInvalidCursor
		}
	}
	if start >= len(filtered) {
		return []menu.Dish{}, "", nil
	}
	end := min(start+limit, len(filtered))
	out := filtered[start:end]
	next := ""
	if end < len(filtered) && len(out) > 0 {
		next = out[len(out)-1].ID
	}
	return out, next, nil
}

func newTestApp() *application {
	return &application{
		logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
		users:  user.NewMemoryStore(),
		auth:   auth.NewService("test-secret-32-bytes-minimum-1234"),
		tokens: auth.NewMemoryRefreshStore(),
	}
}

func TestRoutesAndOldMenuRemoved(t *testing.T) {
	app := newTestApp()
	h := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/menu", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected /menu to return 404, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /v1/health to return 200, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /swagger/doc.json to return 200, got %d", rec.Code)
	}
}

func TestDishesCachingAndETag304(t *testing.T) {
	app := newTestApp()
	h := app.routes()

	for _, path := range []string{"/v1/dishes", "/v1/dishes/d1"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", path, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=60" {
			t.Fatalf("%s: expected Cache-Control public, max-age=60, got %q", path, cc)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("%s: expected non-empty ETag", path)
		}

		req2 := httptest.NewRequest(http.MethodGet, path, nil)
		req2.Header.Set("If-None-Match", etag)
		rec2 := httptest.NewRecorder()
		h.ServeHTTP(rec2, req2)

		if rec2.Code != http.StatusNotModified {
			t.Fatalf("%s: expected 304 on matching ETag, got %d", path, rec2.Code)
		}
		if rec2.Body.Len() != 0 {
			t.Fatalf("%s: expected empty body on 304, got %d bytes", path, rec2.Body.Len())
		}
	}
}

func TestDishesOffsetPagination(t *testing.T) {
	app := &application{
		logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
		dishes: newLargeDishStore(125),
		orders: order.NewMemoryStore(),
	}
	h := app.routes()

	// Default: page=1, limit=20
	req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var resp struct {
		Data []menu.Dish    `json:"data"`
		Meta map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 20 {
		t.Fatalf("expected 20 items by default, got %d", len(resp.Data))
	}
	if resp.Meta["total"] != float64(125) || resp.Meta["pages"] != float64(7) {
		t.Fatalf("unexpected meta: %+v", resp.Meta)
	}

	// Cap at 100 when limit=1000
	req = httptest.NewRequest(http.MethodGet, "/v1/dishes?limit=1000", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 100 || resp.Meta["limit"] != float64(100) {
		t.Fatalf("expected limit capped at 100, got len=%d meta=%+v", len(resp.Data), resp.Meta)
	}

	// page=0 returns 422 (validated rule), page=abc returns 400 (malformed syntax)
	req = httptest.NewRequest(http.MethodGet, "/v1/dishes?page=0", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for page=0, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/dishes?page=abc", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for page=abc, got %d", rec.Code)
	}
}

func TestDishesCursorPagination(t *testing.T) {
	app := newTestApp()
	h := app.routes()

	req := httptest.NewRequest(http.MethodGet, "/v1/dishes?limit=2&after=d8", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Data []menu.Dish    `json:"data"`
		Meta map[string]any `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 2 {
		t.Fatalf("expected 2 items, got %d", len(resp.Data))
	}
	if _, hasTotal := resp.Meta["total"]; hasTotal {
		t.Fatalf("cursor mode must not include total in meta: %+v", resp.Meta)
	}
	if resp.Meta["next_cursor"] == nil || resp.Meta["next_cursor"] == "" {
		t.Fatalf("expected next_cursor in meta: %+v", resp.Meta)
	}
}

func TestOrdersNoStoreAndPatchStatus(t *testing.T) {
	app := newTestApp()
	h := app.routes()

	tok, err := app.auth.NewAccessToken(user.User{ID: "u-1", Role: user.RoleCustomer})
	if err != nil {
		t.Fatal(err)
	}

	// Create an order with +251 phone and items+quantity
	body := `{"area":"Bole","phone":"+251911223344","items":[{"dish_id":"d1","quantity":1},{"dish_id":"d2","quantity":2}]}`
	req := httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if loc == "" {
		t.Fatal("expected Location header")
	}

	// Spaced phone is also accepted after normalization
	bodySpaced := `{"area":"Bole","phone":"0911 22 33 44","items":[{"dish_id":"d1","quantity":1}]}`
	req = httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(bodySpaced))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for spaced phone, got %d: %s", rec.Code, rec.Body.String())
	}

	// Malformed JSON still returns 400, not 422
	req = httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(`{"area":"Bole",`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for malformed JSON, got %d", rec.Code)
	}

	// Three bad fields in one request -> 422 with all three in fields
	badBody := `{"area":"Ayat","phone":"x","items":[{"dish_id":"d1","quantity":1},{"dish_id":"d2","quantity":1},{"dish_id":"d3","quantity":25}]}`
	req = httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(badBody))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid fields, got %d: %s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Error struct {
			Message string            `json:"message"`
			Fields  map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatal(err)
	}
	if errResp.Error.Fields["area"] == "" || errResp.Error.Fields["phone"] == "" || errResp.Error.Fields["items[2].quantity"] == "" {
		t.Fatalf("expected area, phone, and items[2].quantity in fields, got %+v", errResp.Error.Fields)
	}

	// GET /v1/orders/{id} has Cache-Control: no-store
	req = httptest.NewRequest(http.MethodGet, loc, nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control no-store, got %q", cc)
	}

	// Missing status -> 422
	req = httptest.NewRequest(http.MethodPatch, loc, bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for missing status, got %d", rec.Code)
	}

	// Advance placed -> accepted -> cooking -> on_the_way -> delivered
	for _, next := range []string{"accepted", "cooking", "on_the_way", "delivered"} {
		payload := fmt.Sprintf(`{"status":%q}`, next)
		req = httptest.NewRequest(http.MethodPatch, loc, bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("transition to %s: expected 200, got %d: %s", next, rec.Code, rec.Body.String())
		}
	}

	// Illegal transition delivered -> cooking -> 409 Conflict
	req = httptest.NewRequest(http.MethodPatch, loc, bytes.NewBufferString(`{"status":"cooking"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for delivered -> cooking, got %d: %s", rec.Code, rec.Body.String())
	}
}
