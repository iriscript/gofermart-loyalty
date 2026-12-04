package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

func TestAuthRejectsBadAuthorizationHeader(t *testing.T) {
	tokens := auth.NewTokenManager("secret", time.Hour)

	valid, err := tokens.Issue(1)
	require.NoError(t, err)

	foreign, err := auth.NewTokenManager("another-secret", time.Hour).Issue(1)
	require.NoError(t, err)

	expired, err := auth.NewTokenManager("secret", -time.Hour).Issue(1)
	require.NoError(t, err)

	tests := []struct {
		name   string
		header string
	}{
		{name: "missing header", header: ""},
		{name: "basic scheme", header: "Basic abcdef"},
		{name: "lowercase bearer", header: "bearer " + valid},
		{name: "no scheme", header: valid},
		{name: "empty token", header: "Bearer "},
		{name: "whitespace token", header: "Bearer    "},
		{name: "garbage token", header: "Bearer garbage"},
		{name: "foreign secret", header: "Bearer " + foreign},
		{name: "expired token", header: "Bearer " + expired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false

			engine := gin.New()
			engine.Use(Auth(tokens))
			engine.GET("/", func(*gin.Context) {
				called = true
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}

			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.False(t, called)
		})
	}
}

func TestAuthPassesValidToken(t *testing.T) {
	const userID = int64(99)

	tokens := auth.NewTokenManager("secret", time.Hour)

	token, err := tokens.Issue(userID)
	require.NoError(t, err)

	var (
		gotUserID int64
		gotOK     bool
	)

	engine := gin.New()
	engine.Use(Auth(tokens))
	engine.GET("/", func(c *gin.Context) {
		gotUserID, gotOK = UserIDFromContext(c)
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, gotOK)
	assert.Equal(t, userID, gotUserID)
}

func TestAuthTrimsSpacesAroundToken(t *testing.T) {
	tokens := auth.NewTokenManager("secret", time.Hour)

	token, err := tokens.Issue(5)
	require.NoError(t, err)

	engine := gin.New()
	engine.Use(Auth(tokens))
	engine.GET("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer   "+token+"  ")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestUserIDFromContext(t *testing.T) {
	tests := []struct {
		name       string
		setValue   bool
		value      any
		wantUserID int64
		wantOK     bool
	}{
		{name: "missing key", setValue: false},
		{name: "wrong type string", setValue: true, value: "42"},
		{name: "wrong type int", setValue: true, value: 42},
		{name: "correct type", setValue: true, value: int64(42), wantUserID: 42, wantOK: true},
		{name: "zero value", setValue: true, value: int64(0), wantUserID: 0, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			if tt.setValue {
				c.Set(userIDKey, tt.value)
			}

			userID, ok := UserIDFromContext(c)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantUserID, userID)
		})
	}
}
