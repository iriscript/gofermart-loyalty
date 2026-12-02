package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrderServiceCreateInvalidNumber(t *testing.T) {
	for _, number := range []string{"", invalidOrderNumber, "abc", " 12345678903"} {
		repo := &fakeOrderRepo{}

		err := NewOrderService(repo).Create(context.Background(), 1, number)
		require.ErrorIs(t, err, ErrInvalidOrderNumber)
		assert.Zero(t, repo.createCalls)
	}
}

func TestOrderServiceCreateSuccess(t *testing.T) {
	repo := &fakeOrderRepo{}

	require.NoError(t, NewOrderService(repo).Create(context.Background(), 42, validOrderNumber))
	assert.Equal(t, 1, repo.createCalls)
	assert.Equal(t, int64(42), repo.gotUserID)
	assert.Equal(t, validOrderNumber, repo.gotNumber)
}

func TestOrderServiceCreateErrorMapping(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		wantErr error
	}{
		{name: "already uploaded by this user", repoErr: postgres.ErrOrderAlreadyUploaded, wantErr: ErrOrderAlreadyUploaded},
		{name: "owned by another user", repoErr: postgres.ErrOrderOwnedByAnother, wantErr: ErrOrderOwnedByAnother},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeOrderRepo{
				createFn: func(context.Context, int64, string) error {
					return tt.repoErr
				},
			}

			err := NewOrderService(repo).Create(context.Background(), 1, validOrderNumber)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestOrderServiceCreateUnknownRepositoryError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeOrderRepo{
		createFn: func(context.Context, int64, string) error {
			return repoErr
		},
	}

	err := NewOrderService(repo).Create(context.Background(), 1, validOrderNumber)
	require.ErrorIs(t, err, repoErr)
	assert.NotErrorIs(t, err, ErrOrderAlreadyUploaded)
	assert.NotErrorIs(t, err, ErrOrderOwnedByAnother)
	assert.ErrorContains(t, err, "create order")
}

func TestOrderServiceList(t *testing.T) {
	want := []models.Order{
		{Number: validOrderNumber, Status: models.OrderStatusProcessed, Accrual: ptr(points.Points(10050)), UploadedAt: time.Now()},
		{Number: "79927398713", Status: models.OrderStatusNew},
	}
	repo := &fakeOrderRepo{
		listByUserFn: func(context.Context, int64) ([]models.Order, error) {
			return want, nil
		},
	}

	got, err := NewOrderService(repo).List(context.Background(), 42)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, 1, repo.listByUserCalls)
	assert.Equal(t, int64(42), repo.gotUserID)
}

func TestOrderServiceListEmpty(t *testing.T) {
	got, err := NewOrderService(&fakeOrderRepo{}).List(context.Background(), 1)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestOrderServiceListError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeOrderRepo{
		listByUserFn: func(context.Context, int64) ([]models.Order, error) {
			return nil, repoErr
		},
	}

	got, err := NewOrderService(repo).List(context.Background(), 1)
	require.ErrorIs(t, err, repoErr)
	assert.ErrorContains(t, err, "list orders")
	assert.Nil(t, got)
}
