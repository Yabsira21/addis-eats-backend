# Addis Eats API

REST API backend for **Addis Eats** (`v1`).

## Architecture & Versioning Decisions

- **REST Maturity Level:** Level 2 (resources, HTTP methods, and meaningful status codes). Level 3 (HATEOAS hypermedia links) is intentionally omitted because Addis Eats clients are built against this documented contract rather than discovering transitions at runtime; HATEOAS pays off mainly for public APIs whose clients you do not control.
- **Versioning Strategy:** URL path versioning (`/v1/...`) from the first release. Prefixing with `/v1` makes the version explicit in logs, `curl` calls, and caches. Sunset date for `v1`: **none** (active).
- **Statelessness & Caching:** No client session state is held in process memory. Public menu reads (`GET /v1/dishes`, `GET /v1/dishes/{id}`) return `Cache-Control: public, max-age=60` and an `ETag` supporting `If-None-Match` (`304 Not Modified`). Order and auth endpoints return `Cache-Control: no-store`.
- **Authentication (JWT + Rotating Refresh Tokens):**
  - Registration is out of scope for the capstone; three users are seeded at startup (`0911223344` customer `Almaz`, `0922334455` courier `Dawit`, `0933445566` restaurant `Kategna`, all with password `password123`).
  - `POST /v1/auth/login` returns a **15-minute** HS256 JWT `access_token` (`sub`, `role`, `iss`, `aud`, `iat`, `exp`) and a **7-day** opaque single-use `refresh_token` (stored as a SHA-256 hash).
  - `POST /v1/auth/refresh` rotates the refresh token (deletes the old one and issues a new pair).
  - `POST /v1/auth/logout` deletes the refresh token. **What remains valid:** the stateless JWT access token cannot be withdrawn and remains valid until its remaining 15-minute `exp` expires; refreshing is immediately blocked.
  - **Client Token Storage Trade-off:** The recommended client design keeps the short-lived `access_token` in memory and the `refresh_token` in `localStorage` (common compromise) or an `httpOnly` `SameSite` cookie (strongest, requires CSRF protection). Keeping the refresh token in `localStorage` accepts the risk that an XSS vulnerability on the frontend would expose the refresh token.
  - `JWT_SECRET` must be set in the environment before starting the server (`main` refuses to start if missing).

---

## Endpoints (`v1`)

### `GET /v1/health`

Service liveness check.

- **Version:** `v1` (Sunset: none)
- **Success:** `200 OK`
  ```json
  { "data": { "status": "ok" } }
  ```
- **Failures:** None under normal operation (`500` on unexpected server error).

---

### `GET /v1/dishes`

List dishes from the menu with filtering, sorting, and bounded pagination. Supports **offset** mode (`page` + `limit`) and **cursor** mode (`after` + `limit`).

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: public, max-age=60`, `ETag: "<hash>"` (supports `If-None-Match` -> `304 Not Modified` with empty body)

| Param | Type | Default | Max | Notes |
|---|---|---|---|---|
| `fasting` | `bool` | absent | — | `true` or `false` |
| `sort` | `enum` | `name` | — | Allowed: `name`, `price`, `-price` |
| `page` | `int` | `1` | — | Offset mode (`>= 1`). Cannot be combined with `after`. |
| `limit` | `int` | `20` | `100` | Must be `>= 1`. Values `> 100` are clamped to `100`. |
| `after` | `string` | absent | — | Cursor mode: dish ID to start after. Cannot be combined with `page`. |

- **Success (Offset Mode):** `200 OK`
  ```json
  {
    "data": [
      { "id": "d8", "name": "Bayeinetu", "price_santim": 16000, "is_fasting": true }
    ],
    "meta": {
      "page": 1,
      "limit": 20,
      "total": 8,
      "pages": 1,
      "sort": "name",
      "filters": {}
    }
  }
  ```
- **Success (Cursor Mode):** `200 OK` (no `total` or `pages` in `meta`)
  ```json
  {
    "data": [
      { "id": "d1", "name": "Doro Wat", "price_santim": 18500, "is_fasting": false }
    ],
    "meta": {
      "limit": 1,
      "next_cursor": "d1",
      "sort": "name",
      "filters": {}
    }
  }
  ```
- **Success (Conditional):** `304 Not Modified` (empty body when `If-None-Match` matches `ETag`)
- **Failures:**
  - `400 Bad Request` -> unparseable query syntax (`fasting` is not `true`/`false`, `page` or `limit` is not an integer).
  - `422 Unprocessable Entity` -> valid syntax, invalid values: unknown `sort` value, `page < 1`, `limit < 1`, combining `page` and `after`, or unknown `after` cursor ID.
  - `500 Internal Server Error` -> unexpected store failure.

> **Why 400 vs. 422 on `GET /v1/dishes`:** Syntax failures (`page=abc`, `fasting=maybe`) cannot be parsed into typed values and return `400 Bad Request` ("I could not read you"). Once parsed cleanly, semantic/rule failures (`page=0`, `limit=-1`, `sort=invalid`) are checked by `internal/validator` and return `422 Unprocessable Entity` ("I read you and the answer is no") with a machine-readable `fields` map.

---

### `GET /v1/dishes/{id}`

Get a single dish by ID.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: public, max-age=60`, `ETag: "<hash>"` (supports `If-None-Match` -> `304 Not Modified`)
- **Path Params:** `id` (`string`, 1–32 chars, `[a-zA-Z0-9_-]`)
- **Success:** `200 OK`
  ```json
  {
    "data": { "id": "d1", "name": "Doro Wat", "price_santim": 18500, "is_fasting": false }
  }
  ```
- **Success (Conditional):** `304 Not Modified` (empty body when `If-None-Match` matches `ETag`)
- **Failures:**
  - `404 Not Found` -> malformed `id` or dish does not exist.
  - `500 Internal Server Error` -> unexpected store failure.

---

### `POST /v1/orders`

Place a new order and compute `total_santim` (subtotal + 5% service fee + area delivery fee if subtotal < 50,000 santim).

> **Breaking Change (Day 58):** Replaced `dish_ids` with `items` (`[{ "dish_id": "...", "quantity": 1..20 }]`) and moved unserved `area` / unknown `dish_id` from `400` to `422`.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`, `Location: /v1/orders/{id}`
- **Request Body:**
  ```json
  {
    "area": "Bole",
    "phone": "+251911223344",
    "items": [
      { "dish_id": "d1", "quantity": 1 },
      { "dish_id": "d2", "quantity": 2 }
    ]
  }
  ```
  - `area` (`string`, required, trimmed): `Bole`, `Kazanchis`, `Piassa`, or `Megenagna`
  - `phone` (`string`, required): Ethiopian mobile (`09...` or `07...`, 10 digits; spaces, hyphens, and leading `+251` are normalized before validation)
  - `items` (`[]object`, required, 1–50 items, unique `dish_id`):
    - `dish_id` (`string`, required): existing dish ID
    - `quantity` (`int`, required): `1` to `20`
- **Success:** `201 Created` (`Location: /v1/orders/{id}`)
  ```json
  {
    "data": {
      "id": "o-a1b2",
      "area": "Bole",
      "phone": "0911223344",
      "items": [
        { "dish_id": "d1", "name": "Doro Wat", "price_santim": 18500, "quantity": 1 }
      ],
      "status": "placed",
      "total_santim": 22425,
      "placed_at": "2026-12-04T00:00:00Z"
    }
  }
  ```
- **Failures:**
  - `400 Bad Request` -> malformed JSON, unknown fields, or body over 1 MiB.
  - `422 Unprocessable Entity` -> validation failure with `error.fields` keyed by JSON path (e.g. `phone`, `area`, `items`, `items[0].dish_id`, `items[2].quantity`).
  - `500 Internal Server Error` -> unexpected store failure.

---

### `GET /v1/orders`

List all orders.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`
- **Success:** `200 OK`
  ```json
  { "data": [ ... ] }
  ```
- **Failures:**
  - `500 Internal Server Error` -> unexpected store failure.

---

### `GET /v1/orders/{id}`

Get a single order by ID.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`
- **Path Params:** `id` (`string`, 1–32 chars, `[a-zA-Z0-9_-]`)
- **Success:** `200 OK`
  ```json
  { "data": { "id": "o-a1b2", "status": "placed", ... } }
  ```
- **Failures:**
  - `404 Not Found` -> malformed `id` or order does not exist.
  - `500 Internal Server Error` -> unexpected store failure.

---

### `PATCH /v1/orders/{id}`

Advance an order's status. Only `status` is accepted.

Valid transitions:
- `placed` -> `accepted` | `cancelled`
- `accepted` -> `cooking` | `cancelled`
- `cooking` -> `on_the_way` | `cancelled`
- `on_the_way` -> `delivered`
- `delivered`, `cancelled` -> terminal (no transitions allowed)

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`
- **Path Params:** `id` (`string`, 1–32 chars, `[a-zA-Z0-9_-]`)
- **Request Body:**
  ```json
  { "status": "accepted" }
  ```
- **Success:** `200 OK`
  ```json
  { "data": { "id": "o-a1b2", "status": "accepted", ... } }
  ```
- **Failures:**
  - `400 Bad Request` -> malformed JSON or unknown fields.
  - `404 Not Found` -> malformed `id` or order does not exist.
  - `409 Conflict` -> valid status value that violates the state machine (e.g., `delivered` -> `cooking`).
  - `422 Unprocessable Entity` -> missing `status` or unrecognized status value (with `error.fields.status`).
  - `500 Internal Server Error` -> unexpected store failure.

---

## Designed Resource (Day 57 Homework — Couriers, Design Only)

> Not yet implemented in Go (scheduled for Day 64).

### `GET /v1/couriers`

List couriers with optional availability/zone filtering and bounded offset pagination.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`

| Param | Type | Default | Max | Notes |
|---|---|---|---|---|
| `available` | `bool` | absent | — | Filter by availability (`true` / `false`) |
| `zone` | `string` | absent | — | Delivery area (`Bole`, `Kazanchis`, `Piassa`, `Megenagna`) |
| `page` | `int` | `1` | — | Must be `>= 1` |
| `limit` | `int` | `20` | `100` | Clamped to `100` |

- **Success:** `200 OK`
  ```json
  {
    "data": [
      { "id": "c-1a2b", "name": "Abebe Bikila", "phone": "+251911000111", "zone": "Bole", "available": true }
    ],
    "meta": { "page": 1, "limit": 20, "total": 1, "pages": 1 }
  }
  ```
- **Failures:**
  - `400 Bad Request` -> invalid `available` boolean, `page < 1`, or `limit < 1`.

### `POST /v1/couriers`

Register a new courier.

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`, `Location: /v1/couriers/{id}`
- **Request Body:**
  ```json
  { "name": "Abebe Bikila", "phone": "+251911000111", "zone": "Bole" }
  ```
- **Success:** `201 Created` (`Location: /v1/couriers/{id}`)
  ```json
  {
    "data": { "id": "c-1a2b", "name": "Abebe Bikila", "phone": "+251911000111", "zone": "Bole", "available": true }
  }
  ```
- **Failures:**
  - `400 Bad Request` -> malformed JSON or unknown fields.
  - `422 Unprocessable Entity` -> missing `name`, invalid Ethiopian `phone`, or unserved `zone`.

### `PATCH /v1/couriers/{id}`

Partially update a courier's `zone` or `available` status (using pointer fields so `available: false` is distinguished from omitted).

- **Version:** `v1` (Sunset: none)
- **Headers:** `Cache-Control: no-store`
- **Path Params:** `id` (`string`, 1–32 chars, `[a-zA-Z0-9_-]`)
- **Request Body:** (at least one field required)
  ```json
  { "available": false, "zone": "Piassa" }
  ```
- **Success:** `200 OK`
  ```json
  {
    "data": { "id": "c-1a2b", "name": "Abebe Bikila", "phone": "+251911000111", "zone": "Piassa", "available": false }
  }
  ```
- **Failures:**
  - `400 Bad Request` -> malformed JSON, unknown fields, or empty patch body.
  - `404 Not Found` -> malformed `id` or courier does not exist.
  - `422 Unprocessable Entity` -> unserved `zone`.

---

## Day 57 Homework Notes

### 1. Offset vs. Cursor Pagination (Which One to Keep)

If I could keep only one pagination mode for `GET /v1/dishes`, I would keep **offset pagination** (`?page=2&limit=20`). The Addis Eats menu is small and changes infrequently, so the classic weaknesses of offset pagination—skipping 100,000 rows at deep pages and items shifting under high-frequency concurrent inserts—do not meaningfully affect `/v1/dishes`. At the same time, offset pagination gives clients `total` and `pages`, which a restaurant dashboard or mobile menu needs to render page numbers and jump directly to a page.

Cursor pagination (`?after={id}&limit=20`) would be the better choice for a fast-growing, high-churn collection like live `GET /v1/orders` feeds, where constant-time key seeking and stability under concurrent writes matter more than page numbers. For the menu catalog, however, offset pagination is simpler for clients, supports arbitrary page jumps, and matches the domain's actual read pattern.

### 2. Three API Changes (Additive, Breaking, and Deceptively Breaking)

1. **Additive — Adding `"prep_minutes": 15` to `GET /v1/dishes/{id}` response:**
   A client written yesterday ignores unknown JSON keys and continues reading `id`, `name`, `price_santim`, and `is_fasting` without error.
2. **Breaking — Renaming `price_santim` to `price` (and `/menu` to `/dishes`):**
   Every client written yesterday expects `price_santim` (and `/menu`); reading the old key yields `0` / `undefined`, and calling `/menu` returns `404 Not Found`.
3. **Looks Additive, Actually Breaking — Adding a new required field `delivery_note` or tightening validation (e.g., rejecting orders without a `+251` phone prefix or capping `dish_ids` to 5):**
   No existing field was removed or renamed, so it looks harmless in a diff, but requests from yesterday's client that omit `delivery_note` or send local `09...` numbers now fail with `400`/`422`.

---

## HOW TO RUN

```bash
$env:JWT_SECRET="your-32-byte-random-secret"
go run ./cmd/api
```
