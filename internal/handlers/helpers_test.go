package handlers

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/stretchr/testify/require"
)

const (
	userIDKey        = "userID"
	testUserID       = int64(42)
	validOrderNumber = "12345678903"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	m.Run()
}

type fakeUserRepo struct {
	createFn     func(ctx context.Context, login, passwordHash string) (int64, error)
	getByLoginFn func(ctx context.Context, login string) (models.User, error)

	createCalls     int
	getByLoginCalls int
}

func (r *fakeUserRepo) Create(ctx context.Context, login, passwordHash string) (int64, error) {
	r.createCalls++

	if r.createFn == nil {
		return 1, nil
	}
	return r.createFn(ctx, login, passwordHash)
}

func (r *fakeUserRepo) GetByLogin(ctx context.Context, login string) (models.User, error) {
	r.getByLoginCalls++

	if r.getByLoginFn == nil {
		return models.User{}, nil
	}
	return r.getByLoginFn(ctx, login)
}

type fakeOrderRepo struct {
	createFn     func(ctx context.Context, userID int64, number string) error
	listByUserFn func(ctx context.Context, userID int64) ([]models.Order, error)

	createCalls int
	gotUserID   int64
	gotNumber   string
}

func (r *fakeOrderRepo) Create(ctx context.Context, userID int64, number string) error {
	r.createCalls++
	r.gotUserID = userID
	r.gotNumber = number

	if r.createFn == nil {
		return nil
	}
	return r.createFn(ctx, userID, number)
}

func (r *fakeOrderRepo) ListByUser(ctx context.Context, userID int64) ([]models.Order, error) {
	r.gotUserID = userID

	if r.listByUserFn == nil {
		return nil, nil
	}
	return r.listByUserFn(ctx, userID)
}

type fakeBalanceRepo struct {
	getFn             func(ctx context.Context, userID int64) (models.Balance, error)
	withdrawFn        func(ctx context.Context, userID int64, orderNumber string, sum points.Points) error
	listWithdrawalsFn func(ctx context.Context, userID int64) ([]models.Withdrawal, error)

	withdrawCalls  int
	gotUserID      int64
	gotOrderNumber string
	gotSum         points.Points
}

func (r *fakeBalanceRepo) Get(ctx context.Context, userID int64) (models.Balance, error) {
	r.gotUserID = userID

	if r.getFn == nil {
		return models.Balance{}, nil
	}
	return r.getFn(ctx, userID)
}

func (r *fakeBalanceRepo) Withdraw(ctx context.Context, userID int64, orderNumber string, sum points.Points) error {
	r.withdrawCalls++
	r.gotUserID = userID
	r.gotOrderNumber = orderNumber
	r.gotSum = sum

	if r.withdrawFn == nil {
		return nil
	}
	return r.withdrawFn(ctx, userID, orderNumber, sum)
}

func (r *fakeBalanceRepo) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	r.gotUserID = userID

	if r.listWithdrawalsFn == nil {
		return nil, nil
	}
	return r.listWithdrawalsFn(ctx, userID)
}

func newTokens() *auth.TokenManager {
	return auth.NewTokenManager("test-secret", time.Hour)
}

func newEngine(register func(*gin.Engine)) *gin.Engine {
	engine := gin.New()
	register(engine)

	return engine
}

func newEngineWithUser(userID int64, register func(*gin.Engine)) *gin.Engine {
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(userIDKey, userID)
		c.Next()
	})
	register(engine)

	return engine
}

func doRequest(t *testing.T, engine *gin.Engine, method, path string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	return rec
}

func doJSONRequest(t *testing.T, engine *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	return doRequest(t, engine, method, path, strings.NewReader(body))
}

func tokenFromHeader(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	header := rec.Header().Get("Authorization")
	require.True(t, strings.HasPrefix(header, middleware.BearerPrefix))

	return strings.TrimPrefix(header, middleware.BearerPrefix)
}

func mustHash(t *testing.T, password string) string {
	t.Helper()

	hash, err := auth.HashPassword(password)
	require.NoError(t, err)

	return hash
}

func ptr[T any](v T) *T {
	return &v
}
