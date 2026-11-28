package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{
		pool: pool,
	}
}

func (r *OrderRepository) Create(ctx context.Context, userID int64, number string) error {
	const query = `
		INSERT INTO orders (number, user_id)
		VALUES ($1, $2)`

	_, err := r.pool.Exec(ctx, query, number, userID)
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != pgerrcode.UniqueViolation {
		return fmt.Errorf("insert order: %w", err)
	}

	ownerID, err := r.ownerOf(ctx, number)
	if err != nil {
		return err
	}
	if ownerID == userID {
		return ErrOrderAlreadyUploaded
	}

	return ErrOrderOwnedByAnother
}

func (r *OrderRepository) ownerOf(ctx context.Context, number string) (int64, error) {
	const query = `
		SELECT user_id
		FROM orders
		WHERE number = $1`

	var ownerID int64
	if err := r.pool.QueryRow(ctx, query, number).Scan(&ownerID); err != nil {
		return 0, fmt.Errorf("select order owner: %w", err)
	}

	return ownerID, nil
}

func (r *OrderRepository) ListByUser(ctx context.Context, userID int64) ([]models.Order, error) {
	const query = `
		SELECT number, status, accrual, uploaded_at
		FROM orders
		WHERE user_id = $1
		ORDER BY uploaded_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("select user orders: %w", err)
	}

	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Order, error) {
		var order models.Order
		err := row.Scan(&order.Number, &order.Status, &order.Accrual, &order.UploadedAt)
		order.UserID = userID
		return order, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan user orders: %w", err)
	}

	return orders, nil
}
