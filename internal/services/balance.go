package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/luhn"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
)

var (
	ErrInsufficientFunds           = errors.New("insufficient funds")
	ErrInvalidWithdrawalSum        = errors.New("invalid withdrawal sum")
	ErrWithdrawalAlreadyRegistered = errors.New("withdrawal for this order is already registered")
)

type BalanceRepository interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
	Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error
	ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error)
}

type BalanceService struct {
	repo BalanceRepository
}

func NewBalanceService(repo BalanceRepository) *BalanceService {
	return &BalanceService{
		repo: repo,
	}
}

func (s *BalanceService) Get(ctx context.Context, userID int64) (models.Balance, error) {
	balance, err := s.repo.Get(ctx, userID)
	if err != nil {
		return models.Balance{}, fmt.Errorf("get balance: %w", err)
	}

	return balance, nil
}

func (s *BalanceService) Withdraw(ctx context.Context, userID int64, orderNumber string, sum float64) error {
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

func (s *BalanceService) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	withdrawals, err := s.repo.ListWithdrawals(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}

	return withdrawals, nil
}
