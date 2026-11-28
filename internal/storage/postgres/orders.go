package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgerrcode"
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
