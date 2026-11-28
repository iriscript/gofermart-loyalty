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
	ErrInvalidOrderNumber   = errors.New("invalid order number")
	ErrOrderAlreadyUploaded = errors.New("order already uploaded by this user")
	ErrOrderOwnedByAnother  = errors.New("order already uploaded by another user")
)

type OrderRepository interface {
	Create(ctx context.Context, userID int64, number string) error
	ListByUser(ctx context.Context, userID int64) ([]models.Order, error)
}

type OrderService struct {
	repo OrderRepository
}

func NewOrderService(repo OrderRepository) *OrderService {
	return &OrderService{
		repo: repo,
	}
}

func (s *OrderService) Create(ctx context.Context, userID int64, number string) error {
	if !luhn.Valid(number) {
		return ErrInvalidOrderNumber
	}

	err := s.repo.Create(ctx, userID, number)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, postgres.ErrOrderAlreadyUploaded):
		return ErrOrderAlreadyUploaded
	case errors.Is(err, postgres.ErrOrderOwnedByAnother):
		return ErrOrderOwnedByAnother
	default:
		return fmt.Errorf("create order: %w", err)
	}
}

func (s *OrderService) List(ctx context.Context, userID int64) ([]models.Order, error) {
	orders, err := s.repo.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}

	return orders, nil
}
