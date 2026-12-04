package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BalanceRepository computes loyalty balances and stores withdrawals in PostgreSQL.
type BalanceRepository struct {
	pool *pgxpool.Pool
}

// NewBalanceRepository returns a BalanceRepository using pool.
func NewBalanceRepository(pool *pgxpool.Pool) *BalanceRepository {
	return &BalanceRepository{
		pool: pool,
	}
}

// Get computes the user's balance as total accruals minus total withdrawals.
func (r *BalanceRepository) Get(ctx context.Context, userID int64) (models.Balance, error) {
	const query = `
		WITH totals AS (
			SELECT
				((SELECT COALESCE(SUM(accrual), 0) FROM orders WHERE user_id = $1) * 100)::bigint AS accrued,
				((SELECT COALESCE(SUM(sum), 0) FROM withdrawals WHERE user_id = $1) * 100)::bigint AS withdrawn
		)
		SELECT accrued - withdrawn, withdrawn
		FROM totals`

	var current, withdrawn int64
	if err := r.pool.QueryRow(ctx, query, userID).Scan(&current, &withdrawn); err != nil {
		return models.Balance{}, fmt.Errorf("select user balance: %w", err)
	}

	return models.Balance{
		Current:   points.Points(current),
		Withdrawn: points.Points(withdrawn),
	}, nil
}

// Withdraw inserts a withdrawal in a transaction that locks the user row so the balance cannot go negative.
func (r *BalanceRepository) Withdraw(ctx context.Context, userID int64, orderNumber string, sum points.Points) error {
	const lockQuery = `
		SELECT 1
		FROM users
		WHERE id = $1
		FOR UPDATE`

	const existsQuery = `
		SELECT EXISTS (
			SELECT 1
			FROM withdrawals
			WHERE order_number = $1
		)`

	const insertQuery = `
		WITH totals AS (
			SELECT
				((SELECT COALESCE(SUM(accrual), 0) FROM orders WHERE user_id = $1) * 100)::bigint AS accrued,
				((SELECT COALESCE(SUM(sum), 0) FROM withdrawals WHERE user_id = $1) * 100)::bigint AS withdrawn
		)
		INSERT INTO withdrawals (order_number, user_id, sum)
		SELECT $2, $1, $3::numeric / 100
		FROM totals
		WHERE accrued - withdrawn >= $3`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin withdrawal transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, lockQuery, userID); err != nil {
		return fmt.Errorf("lock user row: %w", err)
	}

	var exists bool
	if err := tx.QueryRow(ctx, existsQuery, orderNumber).Scan(&exists); err != nil {
		return fmt.Errorf("check registered withdrawal: %w", err)
	}
	if exists {
		return ErrWithdrawalAlreadyRegistered
	}

	tag, err := tx.Exec(ctx, insertQuery, userID, orderNumber, sum.Hundredths())
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			return ErrWithdrawalAlreadyRegistered
		}
		return fmt.Errorf("insert withdrawal: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrInsufficientFunds
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit withdrawal: %w", err)
	}

	return nil
}

// ListWithdrawals returns the user's withdrawals ordered by processing time, newest first.
func (r *BalanceRepository) ListWithdrawals(ctx context.Context, userID int64) ([]models.Withdrawal, error) {
	const query = `
		SELECT order_number, (sum * 100)::bigint, processed_at
		FROM withdrawals
		WHERE user_id = $1
		ORDER BY processed_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("select user withdrawals: %w", err)
	}

	withdrawals, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Withdrawal, error) {
		var withdrawal models.Withdrawal
		var sumHundredths int64
		err := row.Scan(&withdrawal.OrderNumber, &sumHundredths, &withdrawal.ProcessedAt)
		withdrawal.Sum = points.Points(sumHundredths)
		withdrawal.UserID = userID
		return withdrawal, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan user withdrawals: %w", err)
	}

	return withdrawals, nil
}
