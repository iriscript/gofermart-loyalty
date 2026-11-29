package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/services"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newUserEngine(repo services.UserRepository, tokens *auth.TokenManager) *gin.Engine {
	handler := NewUserHandler(services.NewUserService(repo, tokens))

	return newEngine(func(engine *gin.Engine) {
		engine.POST("/register", handler.Register)
		engine.POST("/login", handler.Login)
	})
}

func TestUserHandlerBadRequests(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"login":`},
		{name: "empty body", body: ``},
		{name: "empty object", body: `{}`},
		{name: "missing password", body: `{"login":"alice"}`},
		{name: "missing login", body: `{"password":"secret"}`},
		{name: "empty login", body: `{"login":"","password":"secret"}`},
		{name: "empty password", body: `{"login":"alice","password":""}`},
		{name: "wrong types", body: `{"login":1,"password":2}`},
		{name: "password too long", body: `{"login":"alice","password":"` + strings.Repeat("a", auth.MaxPasswordBytes+1) + `"}`},
	}

	for _, path := range []string{"/register", "/login"} {
		for _, tt := range tests {
			t.Run(path+" "+tt.name, func(t *testing.T) {
				repo := &fakeUserRepo{}

				rec := doJSONRequest(t, newUserEngine(repo, newTokens()), http.MethodPost, path, tt.body)

				assert.Equal(t, http.StatusBadRequest, rec.Code)
				assert.Zero(t, repo.createCalls)
				assert.Zero(t, repo.getByLoginCalls)
			})
		}
	}
}

func TestUserHandlerRegisterSuccess(t *testing.T) {
	const userID = int64(7)

	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return userID, nil
		},
	}
	tokens := newTokens()

	rec := doJSONRequest(t, newUserEngine(repo, tokens), http.MethodPost, "/register",
		`{"login":"alice","password":"secret"}`)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp tokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.NotEmpty(t, resp.Token)

	assert.Equal(t, "Bearer "+resp.Token, rec.Header().Get("Authorization"))

	parsedID, err := tokens.Parse(resp.Token)
	require.NoError(t, err)
	assert.Equal(t, userID, parsedID)
}

func TestUserHandlerRegisterLoginTaken(t *testing.T) {
	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return 0, postgres.ErrLoginTaken
		},
	}

	rec := doJSONRequest(t, newUserEngine(repo, newTokens()), http.MethodPost, "/register",
		`{"login":"alice","password":"secret"}`)

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Empty(t, rec.Header().Get("Authorization"))
}

func TestUserHandlerRegisterInternalError(t *testing.T) {
	repo := &fakeUserRepo{
		createFn: func(context.Context, string, string) (int64, error) {
			return 0, errors.New("boom")
		},
	}

	rec := doJSONRequest(t, newUserEngine(repo, newTokens()), http.MethodPost, "/register",
		`{"login":"alice","password":"secret"}`)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestUserHandlerLoginSuccess(t *testing.T) {
	const (
		password = "secret"
		userID   = int64(11)
	)

	user := models.User{ID: userID, Login: "alice", PasswordHash: mustHash(t, password)}
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return user, nil
		},
	}
	tokens := newTokens()

	rec := doJSONRequest(t, newUserEngine(repo, tokens), http.MethodPost, "/login",
		`{"login":"alice","password":"`+password+`"}`)

	require.Equal(t, http.StatusOK, rec.Code)

	var resp tokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))

	assert.Equal(t, "Bearer "+resp.Token, rec.Header().Get("Authorization"))

	parsedID, err := tokens.Parse(resp.Token)
	require.NoError(t, err)
	assert.Equal(t, userID, parsedID)
}

func TestUserHandlerLoginInvalidCredentials(t *testing.T) {
	tests := []struct {
		name string
		repo *fakeUserRepo
		body string
	}{
		{
			name: "unknown login",
			repo: &fakeUserRepo{
				getByLoginFn: func(context.Context, string) (models.User, error) {
					return models.User{}, postgres.ErrUserNotFound
				},
			},
			body: `{"login":"nobody","password":"secret"}`,
		},
		{
			name: "wrong password",
			repo: &fakeUserRepo{
				getByLoginFn: func(context.Context, string) (models.User, error) {
					return models.User{ID: 1, PasswordHash: mustHash(t, "right")}, nil
				},
			},
			body: `{"login":"alice","password":"wrong"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doJSONRequest(t, newUserEngine(tt.repo, newTokens()), http.MethodPost, "/login", tt.body)

			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Empty(t, rec.Header().Get("Authorization"))
		})
	}
}

func TestUserHandlerLoginInternalError(t *testing.T) {
	repo := &fakeUserRepo{
		getByLoginFn: func(context.Context, string) (models.User, error) {
			return models.User{}, errors.New("boom")
		},
	}

	rec := doJSONRequest(t, newUserEngine(repo, newTokens()), http.MethodPost, "/login",
		`{"login":"alice","password":"secret"}`)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestUserHandlerAcceptsMaxLengthPassword(t *testing.T) {
	repo := &fakeUserRepo{}

	rec := doJSONRequest(t, newUserEngine(repo, newTokens()), http.MethodPost, "/register",
		`{"login":"alice","password":"`+strings.Repeat("a", auth.MaxPasswordBytes)+`"}`)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, repo.createCalls)
}
