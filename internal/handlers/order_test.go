package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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

func registerOrderRoutes(repo services.OrderRepository) func(*gin.Engine) {
	handler := NewOrderHandler(services.NewOrderService(repo))

	return func(engine *gin.Engine) {
		engine.POST("/orders", handler.CreateOrder)
		engine.GET("/orders", handler.ListOrders)
	}
}

func TestOrderHandlerWithoutUserInContext(t *testing.T) {
	engine := newEngine(registerOrderRoutes(&fakeOrderRepo{}))

	rec := doJSONRequest(t, engine, http.MethodPost, "/orders", validOrderNumber)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)

	rec = doRequest(t, engine, http.MethodGet, "/orders", nil)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestOrderHandlerCreateOrderEmptyBody(t *testing.T) {
	for _, body := range []string{"", "   ", "\n", "\t \n"} {
		repo := &fakeOrderRepo{}
		engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

		rec := doJSONRequest(t, engine, http.MethodPost, "/orders", body)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Zero(t, repo.createCalls)
	}
}

func TestOrderHandlerCreateOrderStatusMapping(t *testing.T) {
	tests := []struct {
		name     string
		repoErr  error
		wantCode int
	}{
		{name: "accepted", repoErr: nil, wantCode: http.StatusAccepted},
		{name: "already uploaded", repoErr: postgres.ErrOrderAlreadyUploaded, wantCode: http.StatusOK},
		{name: "owned by another", repoErr: postgres.ErrOrderOwnedByAnother, wantCode: http.StatusConflict},
		{name: "internal error", repoErr: errors.New("boom"), wantCode: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeOrderRepo{
				createFn: func(context.Context, int64, string) error {
					return tt.repoErr
				},
			}
			engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

			rec := doJSONRequest(t, engine, http.MethodPost, "/orders", validOrderNumber)

			assert.Equal(t, tt.wantCode, rec.Code)
			assert.Equal(t, 1, repo.createCalls)
			assert.Equal(t, testUserID, repo.gotUserID)
			assert.Equal(t, validOrderNumber, repo.gotNumber)
		})
	}
}

func TestOrderHandlerCreateOrderInvalidNumber(t *testing.T) {
	repo := &fakeOrderRepo{}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/orders", "12345678901")

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Zero(t, repo.createCalls)
}

func TestOrderHandlerCreateOrderTrimsBody(t *testing.T) {
	repo := &fakeOrderRepo{}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/orders", "  "+validOrderNumber+"\n")

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Equal(t, validOrderNumber, repo.gotNumber)
}

func TestOrderHandlerCreateOrderLimitsBodySize(t *testing.T) {
	repo := &fakeOrderRepo{}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doJSONRequest(t, engine, http.MethodPost, "/orders", strings.Repeat("1", maxOrderNumberBytes+100))

	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Empty(t, repo.gotNumber)
	assert.Zero(t, repo.createCalls)
}

func TestOrderHandlerListOrdersNoContent(t *testing.T) {
	tests := []struct {
		name string
		repo *fakeOrderRepo
	}{
		{
			name: "nil slice",
			repo: &fakeOrderRepo{
				listByUserFn: func(context.Context, int64) ([]models.Order, error) {
					return nil, nil
				},
			},
		},
		{
			name: "empty slice",
			repo: &fakeOrderRepo{
				listByUserFn: func(context.Context, int64) ([]models.Order, error) {
					return []models.Order{}, nil
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := newEngineWithUser(testUserID, registerOrderRoutes(tt.repo))

			rec := doRequest(t, engine, http.MethodGet, "/orders", nil)

			assert.Equal(t, http.StatusNoContent, rec.Code)
			assert.Empty(t, rec.Body.Bytes())
		})
	}
}

func TestOrderHandlerListOrdersInternalError(t *testing.T) {
	repo := &fakeOrderRepo{
		listByUserFn: func(context.Context, int64) ([]models.Order, error) {
			return nil, errors.New("boom")
		},
	}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/orders", nil)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestOrderHandlerListOrdersSuccess(t *testing.T) {
	uploadedAt := time.Date(2026, 11, 29, 10, 20, 30, 0, time.UTC)

	repo := &fakeOrderRepo{
		listByUserFn: func(context.Context, int64) ([]models.Order, error) {
			return []models.Order{
				{Number: validOrderNumber, Status: models.OrderStatusProcessed, Accrual: ptr(points.Points(72998)), UploadedAt: uploadedAt},
				{Number: "79927398713", Status: models.OrderStatusNew, UploadedAt: uploadedAt},
			}, nil
		},
	}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doRequest(t, engine, http.MethodGet, "/orders", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, testUserID, repo.gotUserID)

	var decoded []orderResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &decoded))
	require.Len(t, decoded, 2)

	assert.Equal(t, validOrderNumber, decoded[0].Number)
	assert.Equal(t, models.OrderStatusProcessed, decoded[0].Status)
	require.NotNil(t, decoded[0].Accrual)
	assert.Equal(t, points.Points(72998), *decoded[0].Accrual)
	assert.True(t, uploadedAt.Equal(decoded[0].UploadedAt))

	assert.Equal(t, models.OrderStatusNew, decoded[1].Status)
	assert.Nil(t, decoded[1].Accrual)

	var raw []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	assert.Equal(t, 729.98, raw[0]["accrual"])
	assert.NotContains(t, raw[1], "accrual")
	assert.Equal(t, "2026-11-29T10:20:30Z", raw[0]["uploaded_at"])
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("broken body")
}

func TestOrderHandlerCreateOrderUnreadableBody(t *testing.T) {
	repo := &fakeOrderRepo{}
	engine := newEngineWithUser(testUserID, registerOrderRoutes(repo))

	rec := doRequest(t, engine, http.MethodPost, "/orders", failingReader{})

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Zero(t, repo.createCalls)
}
