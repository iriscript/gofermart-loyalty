package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/handlers"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testUserID   = int64(42)
	testPassword = "secret"
)

type stubUserRepo struct {
	passwordHash string
}

func (stubUserRepo) Create(context.Context, string, string) (int64, error) {
	return testUserID, nil
}

func (r stubUserRepo) GetByLogin(context.Context, string) (models.User, error) {
	return models.User{ID: testUserID, PasswordHash: r.passwordHash}, nil
}

type stubOrderRepo struct{}

func (stubOrderRepo) Create(context.Context, int64, string) error {
	return nil
}

func (stubOrderRepo) ListByUser(context.Context, int64) ([]models.Order, error) {
	return []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}}, nil
}

type stubBalanceRepo struct{}

func (stubBalanceRepo) Get(context.Context, int64) (models.Balance, error) {
	return models.Balance{}, nil
}

func (stubBalanceRepo) Withdraw(context.Context, int64, string, points.Points) error {
	return nil
}

func (stubBalanceRepo) ListWithdrawals(context.Context, int64) ([]models.Withdrawal, error) {
	return []models.Withdrawal{{OrderNumber: "12345678903", Sum: 1000}}, nil
}

func newTestRouter(t *testing.T, authHandler gin.HandlerFunc) *gin.Engine {
	t.Helper()

	tokens := auth.NewTokenManager("test-secret", time.Hour)

	passwordHash, err := auth.HashPassword(testPassword)
	require.NoError(t, err)

	return InitRouter(Handlers{
		User:    handlers.NewUserHandler(services.NewUserService(stubUserRepo{passwordHash: passwordHash}, tokens)),
		Order:   handlers.NewOrderHandler(services.NewOrderService(stubOrderRepo{})),
		Balance: handlers.NewBalanceHandler(services.NewBalanceService(stubBalanceRepo{})),
		Auth:    authHandler,
	})
}

func do(t *testing.T, engine *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	return rec
}

func securedRoutes() []struct {
	method string
	path   string
	body   string
} {
	return []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/api/user/orders", body: "12345678903"},
		{method: http.MethodGet, path: "/api/user/orders"},
		{method: http.MethodGet, path: "/api/user/balance"},
		{method: http.MethodPost, path: "/api/user/balance/withdraw", body: `{"order":"12345678903","sum":10}`},
		{method: http.MethodGet, path: "/api/user/withdrawals"},
	}
}

func TestRouterPublicRoutesSkipAuth(t *testing.T) {
	engine := newTestRouter(t, func(c *gin.Context) {
		c.AbortWithStatus(http.StatusUnauthorized)
	})

	for _, path := range []string{"/api/user/register", "/api/user/login"} {
		t.Run(path, func(t *testing.T) {
			rec := do(t, engine, http.MethodPost, path, `{"login":"alice","password":"`+testPassword+`"}`)

			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}

func TestRouterSecuredRoutesRequireAuth(t *testing.T) {
	authCalls := 0
	engine := newTestRouter(t, func(c *gin.Context) {
		authCalls++
		c.AbortWithStatus(http.StatusUnauthorized)
	})

	for _, route := range securedRoutes() {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			before := authCalls

			rec := do(t, engine, route.method, route.path, route.body)

			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Equal(t, before+1, authCalls)
		})
	}
}

func TestRouterSecuredRoutesReachHandlers(t *testing.T) {
	engine := newTestRouter(t, func(c *gin.Context) {
		c.Set("userID", testUserID)
		c.Next()
	})

	wantCodes := map[string]int{
		"POST /api/user/orders":           http.StatusAccepted,
		"GET /api/user/orders":            http.StatusOK,
		"GET /api/user/balance":           http.StatusOK,
		"POST /api/user/balance/withdraw": http.StatusOK,
		"GET /api/user/withdrawals":       http.StatusOK,
	}

	for _, route := range securedRoutes() {
		key := route.method + " " + route.path

		t.Run(key, func(t *testing.T) {
			rec := do(t, engine, route.method, route.path, route.body)

			assert.Equal(t, wantCodes[key], rec.Code)
		})
	}
}

func TestRouterUnknownRoutes(t *testing.T) {
	engine := newTestRouter(t, func(c *gin.Context) {
		c.Next()
	})

	tests := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/"},
		{method: http.MethodGet, path: "/api/user/unknown"},
		{method: http.MethodGet, path: "/api/user/register"},
		{method: http.MethodDelete, path: "/api/user/orders"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := do(t, engine, tt.method, tt.path, "")

			assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, rec.Code)
		})
	}
}

func TestRouterRecoversFromPanic(t *testing.T) {
	engine := newTestRouter(t, func(*gin.Context) {
		panic("handler exploded")
	})

	rec := httptest.NewRecorder()

	require.NotPanics(t, func() {
		engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/user/balance", nil))
	})
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestRouterAppliesCompression(t *testing.T) {
	engine := newTestRouter(t, func(c *gin.Context) {
		c.Set("userID", testUserID)
		c.Next()
	})

	req := httptest.NewRequest(http.MethodGet, "/api/user/orders", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))
	assert.Equal(t, "Accept-Encoding", rec.Header().Get("Vary"))
}
