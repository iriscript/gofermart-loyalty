package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/luhn"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
)

var (
	// ErrInsufficientFunds means the balance is below the requested withdrawal.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrInvalidWithdrawalSum means the requested withdrawal sum is not positive.
	ErrInvalidWithdrawalSum = errors.New("invalid withdrawal sum")
	// ErrWithdrawalAlreadyRegistered means a withdrawal for this order already exists.
	ErrWithdrawalAlreadyRegistered = errors.New("withdrawal for this order is already registered")
)

// BalanceRepository reads the loyalty balance and records withdrawals.
type BalanceRepository interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
	Withdraw(ctx context.Context, userID int64, orderNumber string, sum points.Points) error
	ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error)
}

// BalanceService reports the loyalty balance and spends points on orders.
type BalanceService struct {
	repo BalanceRepository
}

// NewBalanceService returns a BalanceService backed by repo.
func NewBalanceService(repo BalanceRepository) *BalanceService {
	return &BalanceService{
		repo: repo,
	}
}

// Get returns the user's current balance and the total amount withdrawn.
func (s *BalanceService) Get(ctx context.Context, userID int64) (models.Balance, error) {
	balance, err := s.repo.Get(ctx, userID)
	if err != nil {
		return models.Balance{}, fmt.Errorf("get balance: %w", err)
	}

	return balance, nil
}

// Withdraw validates the request and spends sum of loyalty points on orderNumber.
func (s *BalanceService) Withdraw(ctx context.Context, userID int64, orderNumber string, sum points.Points) error {
	if !luhn.Valid(orderNumber) {
		return ErrInvalidOrderNumber
	}
	if sum <= 0 {
		return ErrInvalidWithdrawalSum
	}

	err := s.repo.Withdraw(ctx, userID, orderNumber, sum)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, postgres.ErrInsufficientFunds):
		return ErrInsufficientFunds
	case errors.Is(err, postgres.ErrWithdrawalAlreadyRegistered):
		return ErrWithdrawalAlreadyRegistered
	default:
		return fmt.Errorf("withdraw: %w", err)
	}
}

// ListWithdrawals returns the user's withdrawals, newest first.
func (s *BalanceService) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	withdrawals, err := s.repo.ListWithdrawals(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}

	return withdrawals, nil
}
