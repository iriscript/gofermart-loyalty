package services

import (
	"context"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/models"
)

type BalanceRepository interface {
	Get(ctx context.Context, userID int64) (models.Balance, error)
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
