package postgres

import (
	"context"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BalanceRepository struct {
	pool *pgxpool.Pool
}

func NewBalanceRepository(pool *pgxpool.Pool) *BalanceRepository {
	return &BalanceRepository{
		pool: pool,
	}
}

func (r *BalanceRepository) Get(ctx context.Context, userID int64) (models.Balance, error) {
	const query = `
		WITH accrued AS (
			SELECT COALESCE(SUM(accrual), 0) AS total
			FROM orders
			WHERE user_id = $1
		), withdrawn AS (
			SELECT COALESCE(SUM(sum), 0) AS total
			FROM withdrawals
			WHERE user_id = $1
		)
		SELECT accrued.total - withdrawn.total, withdrawn.total
		FROM accrued, withdrawn`

	var balance models.Balance
	err := r.pool.QueryRow(ctx, query, userID).Scan(&balance.Current, &balance.Withdrawn)
	if err != nil {
		return models.Balance{}, fmt.Errorf("select user balance: %w", err)
	}

	return balance, nil
}
