package main

import (
	"encoding/json"
	"net/http"

	"github.com/Yabsira21/addis-eats-backend/internal/auth"
	"github.com/Yabsira21/addis-eats-backend/internal/order"
	"github.com/Yabsira21/addis-eats-backend/internal/user"
	"github.com/Yabsira21/addis-eats-backend/internal/validator"
	"golang.org/x/crypto/bcrypt"
)

type loginRequest struct {
	Phone    string `json:"phone" example:"0911223344"`
	Password string `json:"password" example:"password123"`
}

func (in *loginRequest) Normalize() {
	in.Phone = validator.NormalizePhone(in.Phone)
}

func (in loginRequest) Validate(v *validator.Validator) {
	v.Check(in.Phone != "", "phone", "must be provided")
	v.Check(validator.Matches(in.Phone, validator.PhoneRx), "phone", "must be a valid TeleBirr number")
	v.Check(in.Password != "", "password", "must be provided")
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" example:"rt_..."`
}

func (in refreshRequest) Validate(v *validator.Validator) {
	v.Check(in.RefreshToken != "", "refresh_token", "must be provided")
}

type authUserSummary struct {
	ID   string    `json:"id" example:"u-1"`
	Role user.Role `json:"role" example:"customer"`
}

type tokenPairData struct {
	AccessToken  string          `json:"access_token" example:"eyJhbGciOiJIUzI1NiIs..."`
	TokenType    string          `json:"token_type" example:"Bearer"`
	ExpiresIn    int             `json:"expires_in" example:"900"`
	RefreshToken string          `json:"refresh_token" example:"rt_9f2c8a..."`
	User         authUserSummary `json:"user"`
}

type AuthResponse struct {
	Data tokenPairData `json:"data"`
}

type LogoutResponse struct {
	Data map[string]string `json:"data"`
}

func (app *application) issueTokenPair(w http.ResponseWriter, r *http.Request, u user.User) {
	access, err := app.auth.NewAccessToken(u)
	if err != nil {
		app.handleError(w, r, err)
		return
	}
	refresh, err := app.tokens.Issue(u.ID)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	app.ok(w, envelope{
		"data": tokenPairData{
			AccessToken:  access,
			TokenType:    "Bearer",
			ExpiresIn:    int(auth.AccessTokenTTL.Seconds()),
			RefreshToken: refresh,
			User: authUserSummary{
				ID:   u.ID,
				Role: u.Role,
			},
		},
	})
}

// @Summary      Log in
// @Description  Authenticate with phone and password to receive a 15-minute JWT access token and a 7-day rotating refresh token.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      loginRequest  true  "Login credentials"
// @Success      200   {object}  AuthResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /v1/auth/login [post]
func (app *application) login(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	var in loginRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	in.Normalize()
	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	u, err := app.users.ByPhone(in.Phone)
	if err != nil {
		// Compare against a dummy hash so unknown-phone timing matches wrong-password timing.
		_ = bcrypt.CompareHashAndPassword(user.DummyHash, []byte(in.Password))
		app.loggerFrom(r).Info("login failed", "phone", order.Phone(in.Phone))
		app.invalidCredentials(w)
		return
	}

	if !u.PasswordMatches(in.Password) {
		app.loggerFrom(r).Info("login failed", "phone", u.Phone)
		app.invalidCredentials(w)
		return
	}

	app.issueTokenPair(w, r, u)
}

// @Summary      Refresh access token
// @Description  Exchange a valid refresh token for a new access/refresh pair (single-use rotation).
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      refreshRequest  true  "Refresh token"
// @Success      200   {object}  AuthResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      401   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Failure      500   {object}  ErrorResponse
// @Router       /v1/auth/refresh [post]
func (app *application) refresh(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	var in refreshRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	rt, err := app.tokens.Lookup(in.RefreshToken)
	if err != nil {
		app.invalidCredentials(w)
		return
	}

	// Single-use rotation: delete old token before issuing a new pair.
	app.tokens.Delete(rt.Hash)

	u, err := app.users.ByID(rt.UserID)
	if err != nil {
		app.invalidCredentials(w)
		return
	}

	app.issueTokenPair(w, r, u)
}

// @Summary      Log out
// @Description  Revoke the provided refresh token. Any previously issued access token remains valid until its 15-minute expiry.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      refreshRequest  true  "Refresh token to revoke"
// @Success      200   {object}  LogoutResponse
// @Failure      400   {object}  ErrorResponse
// @Failure      422   {object}  ValidationErrorResponse
// @Router       /v1/auth/logout [post]
func (app *application) logout(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1_048_576)

	var in refreshRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		app.badRequest(w, "malformed JSON body")
		return
	}

	v := validator.New()
	in.Validate(v)
	if !v.Valid() {
		app.failedValidation(w, v.Errors)
		return
	}

	app.tokens.DeleteByRaw(in.RefreshToken)
	w.Header().Set("Cache-Control", "no-store")
	app.ok(w, envelope{"data": map[string]string{"status": "logged_out"}})
}
