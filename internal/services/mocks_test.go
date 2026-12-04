package services

import (
	"context"
	"testing"
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/stretchr/testify/require"
)

const (
	validOrderNumber   = "12345678903"
	invalidOrderNumber = "12345678901"
)

type fakeUserRepo struct {
	createFn     func(ctx context.Context, login, passwordHash string) (int64, error)
	getByLoginFn func(ctx context.Context, login string) (models.User, error)

	createCalls     int
	getByLoginCalls int
	gotLogin        string
	gotPasswordHash string
}

func (r *fakeUserRepo) Create(ctx context.Context, login, passwordHash string) (int64, error) {
	r.createCalls++
	r.gotLogin = login
	r.gotPasswordHash = passwordHash

	if r.createFn == nil {
		return 0, nil
	}
	return r.createFn(ctx, login, passwordHash)
}

func (r *fakeUserRepo) GetByLogin(ctx context.Context, login string) (models.User, error) {
	r.getByLoginCalls++
	r.gotLogin = login

	if r.getByLoginFn == nil {
		return models.User{}, nil
	}
	return r.getByLoginFn(ctx, login)
}

type fakeOrderRepo struct {
	createFn     func(ctx context.Context, userID int64, number string) error
	listByUserFn func(ctx context.Context, userID int64) ([]models.Order, error)

	createCalls     int
	listByUserCalls int
	gotUserID       int64
	gotNumber       string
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
	r.listByUserCalls++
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

	getCalls             int
	withdrawCalls        int
	listWithdrawalsCalls int
	gotUserID            int64
	gotOrderNumber       string
	gotSum               points.Points
}

func (r *fakeBalanceRepo) Get(ctx context.Context, userID int64) (models.Balance, error) {
	r.getCalls++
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
	r.listWithdrawalsCalls++
	r.gotUserID = userID

	if r.listWithdrawalsFn == nil {
		return nil, nil
	}
	return r.listWithdrawalsFn(ctx, userID)
}

func newTokens() *auth.TokenManager {
	return auth.NewTokenManager("test-secret", time.Hour)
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
