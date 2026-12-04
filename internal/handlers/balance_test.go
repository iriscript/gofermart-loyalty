package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/services"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func registerBalanceRoutes(repo services.BalanceRepository) func(*gin.Engine) {
	handler := NewBalanceHandler(services.NewBalanceService(repo))

	return func(engine *gin.Engine) {
		engine.GET("/balance", handler.GetBalance)
		engine.POST("/balance/withdraw", handler.Withdraw)
		engine.GET("/withdrawals", handler.ListWithdrawals)
	}
}

func TestBalanceHandlerWithoutUserInContext(t *testing.T) {
	engine := newEngine(registerBalanceRoutes(&fakeBalanceRepo{}))

	tests := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/balance"},
		{method: http.MethodPost, path: "/balance/withdraw", body: `{"order":"12345678903","sum":10}`},
		{method: http.MethodGet, path: "/withdrawals"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := doJSONRequest(t, engine, tt.method, tt.path, tt.body)
			assert.Equal(t, http.StatusInternalServerError, rec.Code)
		})
	}
}

func TestBalanceHandlerGetBalanceSuccess(t *testing.T) {
	repo := &fakeBalanceRepo{
		getFn: func(context.Context, int64) (models.Balance, error) {
			return models.Balance{Current: 50050, Withdrawn: 4200}, nil
		},
	}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/balance", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, testUserID, repo.gotUserID)

	var decoded balanceResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
	assert.Equal(t, points.Points(50050), decoded.Current)
	assert.Equal(t, points.Points(4200), decoded.Withdrawn)

	assert.Equal(t, `{"current":500.5,"withdrawn":42}`, rec.Body.String())
}

func TestBalanceHandlerGetBalanceInternalError(t *testing.T) {
	repo := &fakeBalanceRepo{
		getFn: func(context.Context, int64) (models.Balance, error) {
			return models.Balance{}, errors.New("boom")
		},
	}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/balance", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestBalanceHandlerWithdrawBadRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed json", body: `{"order":`},
		{name: "empty body", body: ``},
		{name: "missing sum", body: `{"order":"12345678903"}`},
		{name: "null sum", body: `{"order":"12345678903","sum":null}`},
		{name: "missing order", body: `{"sum":10}`},
		{name: "empty order", body: `{"order":"","sum":10}`},
		{name: "sum of wrong type", body: `{"order":"12345678903","sum":"10"}`},
		{name: "sum finer than a hundredth", body: `{"order":"12345678903","sum":10.005}`},
		{name: "sum far finer than a hundredth", body: `{"order":"12345678903","sum":0.001}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeBalanceRepo{}
			engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

			rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw", tt.body)

			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Zero(t, repo.withdrawCalls)
		})
	}
}

func TestBalanceHandlerWithdrawSuccess(t *testing.T) {
	repo := &fakeBalanceRepo{}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw",
		`{"order":"`+validOrderNumber+`","sum":751}`)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, repo.withdrawCalls)
	assert.Equal(t, testUserID, repo.gotUserID)
	assert.Equal(t, validOrderNumber, repo.gotOrderNumber)
	assert.Equal(t, points.Points(75100), repo.gotSum)
}

func TestBalanceHandlerWithdrawUnprocessableEntity(t *testing.T) {
	repo := &fakeBalanceRepo{}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw",
		`{"order":"12345678901","sum":10}`)

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Zero(t, repo.withdrawCalls)
}

func TestBalanceHandlerWithdrawUnprocessableEntityOnNonPositiveSum(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "zero sum", body: `{"order":"` + validOrderNumber + `","sum":0}`},
		{name: "negative sum", body: `{"order":"` + validOrderNumber + `","sum":-10}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeBalanceRepo{}
			engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

			rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw", tt.body)

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			assert.Zero(t, repo.withdrawCalls)
		})
	}
}

func TestBalanceHandlerWithdrawPaymentRequired(t *testing.T) {
	repo := &fakeBalanceRepo{
		withdrawFn: func(context.Context, int64, string, points.Points) error {
			return postgres.ErrInsufficientFunds
		},
	}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw",
		`{"order":"`+validOrderNumber+`","sum":1000000}`)

	assert.Equal(t, http.StatusPaymentRequired, rec.Code)
}

func TestBalanceHandlerWithdrawInternalError(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
	}{
		{name: "unexpected repository failure", repoErr: errors.New("boom")},
		{name: "withdrawal already registered", repoErr: postgres.ErrWithdrawalAlreadyRegistered},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeBalanceRepo{
				withdrawFn: func(context.Context, int64, string, points.Points) error {
					return tt.repoErr
				},
			}
			engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

			rec := doJSONRequest(t, engine, http.MethodPost, "/balance/withdraw",
				`{"order":"`+validOrderNumber+`","sum":10}`)

			assert.Equal(t, http.StatusInternalServerError, rec.Code)
		})
	}
}

func TestBalanceHandlerListWithdrawalsNoContent(t *testing.T) {
	repos := map[string]*fakeBalanceRepo{
		"nil slice": {
			listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
				return nil, nil
			},
		},
		"empty slice": {
			listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
				return []models.Withdrawal{}, nil
			},
		},
	}

	for name, repo := range repos {
		t.Run(name, func(t *testing.T) {
			engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

			rec := doRequest(t, engine, http.MethodGet, "/withdrawals", nil)

			assert.Equal(t, http.StatusNoContent, rec.Code)
			assert.Empty(t, rec.Body.Bytes())
		})
	}
}

func TestBalanceHandlerListWithdrawalsInternalError(t *testing.T) {
	repo := &fakeBalanceRepo{
		listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
			return nil, errors.New("boom")
		},
	}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/withdrawals", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestBalanceHandlerListWithdrawalsSuccess(t *testing.T) {
	processedAt := time.Date(2026, 11, 29, 10, 20, 30, 0, time.UTC)

	repo := &fakeBalanceRepo{
		listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
			return []models.Withdrawal{
				{OrderNumber: validOrderNumber, Sum: 75100, ProcessedAt: processedAt},
				{OrderNumber: "79927398713", Sum: 50, ProcessedAt: processedAt},
			}, nil
		},
	}
	engine := newEngineWithUser(testUserID, registerBalanceRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/withdrawals", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, testUserID, repo.gotUserID)

	var decoded []withdrawalResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
	require.Len(t, decoded, 2)

	assert.Equal(t, validOrderNumber, decoded[0].Order)
	assert.Equal(t, points.Points(75100), decoded[0].Sum)
	assert.True(t, processedAt.Equal(decoded[0].ProcessedAt))
	assert.Equal(t, points.Points(50), decoded[1].Sum)

	var raw []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	assert.Contains(t, raw[0], "order")
	assert.Equal(t, 751.0, raw[0]["sum"])
	assert.Equal(t, 0.5, raw[1]["sum"])
	assert.Equal(t, "2026-11-29T10:20:30Z", raw[0]["processed_at"])
}
