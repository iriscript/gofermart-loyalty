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

func TestBalanceServiceGet(t *testing.T) {
	want := models.Balance{Current: 50050, Withdrawn: 4200}
	repo := &fakeBalanceRepo{
		getFn: func(context.Context, int64) (models.Balance, error) {
			return want, nil
		},
	}

	got, err := NewBalanceService(repo).Get(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, 1, repo.getCalls)
	assert.Equal(t, int64(7), repo.gotUserID)
}

func TestBalanceServiceGetError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeBalanceRepo{
		getFn: func(context.Context, int64) (models.Balance, error) {
			return models.Balance{Current: 1}, repoErr
		},
	}

	got, err := NewBalanceService(repo).Get(context.Background(), 7)
	require.ErrorIs(t, err, repoErr)
	assert.ErrorContains(t, err, "get balance")
	assert.Equal(t, models.Balance{}, got)
}

func TestBalanceServiceWithdrawInvalidNumber(t *testing.T) {
	for _, number := range []string{"", invalidOrderNumber, "not-a-number"} {
		repo := &fakeBalanceRepo{}

		err := NewBalanceService(repo).Withdraw(context.Background(), 1, number, 10)
		require.ErrorIs(t, err, ErrInvalidOrderNumber)
		assert.Zero(t, repo.withdrawCalls)
	}
}

func TestBalanceServiceWithdrawInvalidSum(t *testing.T) {
	for _, sum := range []points.Points{0, -1, -100} {
		repo := &fakeBalanceRepo{}

		err := NewBalanceService(repo).Withdraw(context.Background(), 1, validOrderNumber, sum)
		require.ErrorIs(t, err, ErrInvalidWithdrawalSum)
		assert.Zero(t, repo.withdrawCalls)
	}
}

func TestBalanceServiceWithdrawSuccess(t *testing.T) {
	repo := &fakeBalanceRepo{}

	require.NoError(t, NewBalanceService(repo).Withdraw(context.Background(), 42, validOrderNumber, points.Points(9990)))
	assert.Equal(t, 1, repo.withdrawCalls)
	assert.Equal(t, int64(42), repo.gotUserID)
	assert.Equal(t, validOrderNumber, repo.gotOrderNumber)
	assert.Equal(t, points.Points(9990), repo.gotSum)
}

func TestBalanceServiceWithdrawErrorMapping(t *testing.T) {
	tests := []struct {
		name    string
		repoErr error
		wantErr error
	}{
		{name: "insufficient funds", repoErr: postgres.ErrInsufficientFunds, wantErr: ErrInsufficientFunds},
		{name: "already registered", repoErr: postgres.ErrWithdrawalAlreadyRegistered, wantErr: ErrWithdrawalAlreadyRegistered},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeBalanceRepo{
				withdrawFn: func(context.Context, int64, string, points.Points) error {
					return tt.repoErr
				},
			}

			err := NewBalanceService(repo).Withdraw(context.Background(), 1, validOrderNumber, 10)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestBalanceServiceWithdrawUnknownRepositoryError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeBalanceRepo{
		withdrawFn: func(context.Context, int64, string, points.Points) error {
			return repoErr
		},
	}

	err := NewBalanceService(repo).Withdraw(context.Background(), 1, validOrderNumber, 10)
	require.ErrorIs(t, err, repoErr)
	assert.NotErrorIs(t, err, ErrInsufficientFunds)
	assert.NotErrorIs(t, err, ErrWithdrawalAlreadyRegistered)
	assert.ErrorContains(t, err, "withdraw")
}

func TestBalanceServiceListWithdrawals(t *testing.T) {
	want := []models.Withdrawal{
		{OrderNumber: validOrderNumber, Sum: 1000, ProcessedAt: time.Now()},
	}
	repo := &fakeBalanceRepo{
		listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
			return want, nil
		},
	}

	got, err := NewBalanceService(repo).ListWithdrawals(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	assert.Equal(t, 1, repo.listWithdrawalsCalls)
	assert.Equal(t, int64(7), repo.gotUserID)
}

func TestBalanceServiceListWithdrawalsEmpty(t *testing.T) {
	got, err := NewBalanceService(&fakeBalanceRepo{}).ListWithdrawals(context.Background(), 1)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestBalanceServiceListWithdrawalsError(t *testing.T) {
	repoErr := errors.New("boom")
	repo := &fakeBalanceRepo{
		listWithdrawalsFn: func(context.Context, int64) ([]models.Withdrawal, error) {
			return nil, repoErr
		},
	}

	got, err := NewBalanceService(repo).ListWithdrawals(context.Background(), 1)
	require.ErrorIs(t, err, repoErr)
	assert.ErrorContains(t, err, "list withdrawals")
	assert.Nil(t, got)
}
