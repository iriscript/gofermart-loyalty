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

// OrderRepository stores uploaded orders in PostgreSQL.
type OrderRepository struct {
	pool *pgxpool.Pool
}

// NewOrderRepository returns an OrderRepository using pool.
func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{
		pool: pool,
	}
}

// Create inserts an order, distinguishing a repeated upload by the same user from one owned by another.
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

// ListByUser returns the user's orders ordered by upload time, newest first.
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

// ListPending returns up to limit unfinished orders, least recently polled first.
func (r *OrderRepository) ListPending(ctx context.Context, limit int) ([]models.Order, error) {
	const query = `
		SELECT number, user_id, status, accrual, uploaded_at
		FROM orders
		WHERE status IN ('NEW', 'PROCESSING')
		ORDER BY polled_at NULLS FIRST, uploaded_at
		LIMIT $1`

	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("select pending orders: %w", err)
	}

	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Order, error) {
		var order models.Order
		err := row.Scan(&order.Number, &order.UserID, &order.Status, &order.Accrual, &order.UploadedAt)
		return order, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan pending orders: %w", err)
	}

	return orders, nil
}

// UpdateStatus stores the status and accrual reported by the accrual system and marks the order polled.
func (r *OrderRepository) UpdateStatus(ctx context.Context, number string, status models.OrderStatus, accrual *float64) error {
	const query = `
		UPDATE orders
		SET status = $2, accrual = $3::numeric, polled_at = now()
		WHERE number = $1`

	if _, err := r.pool.Exec(ctx, query, number, status, accrual); err != nil {
		return fmt.Errorf("update order status: %w", err)
	}

	return nil
}

// MarkPolled records a poll attempt that left the order unchanged.
func (r *OrderRepository) MarkPolled(ctx context.Context, number string) error {
	const query = `
		UPDATE orders
		SET polled_at = now()
		WHERE number = $1`

	if _, err := r.pool.Exec(ctx, query, number); err != nil {
		return fmt.Errorf("mark order polled: %w", err)
	}

	return nil
}
