package integration

import (
	"context"
	"strconv"
	"testing"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserRepositoryCreateAndGetByLogin(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewUserRepository(pool)
	ctx := context.Background()

	id, err := repo.Create(ctx, "alice", "stored-hash")
	require.NoError(t, err)
	assert.Positive(t, id)

	user, err := repo.GetByLogin(ctx, "alice")
	require.NoError(t, err)

	assert.Equal(t, id, user.ID)
	assert.Equal(t, "alice", user.Login)
	assert.Equal(t, "stored-hash", user.PasswordHash)
	assert.False(t, user.CreatedAt.IsZero())
}

func TestUserRepositoryCreateDuplicateLogin(t *testing.T) {
	pool := newTestPool(t)
	repo := postgres.NewUserRepository(pool)
	ctx := context.Background()

	_, err := repo.Create(ctx, "alice", "hash")
	require.NoError(t, err)

	_, err = repo.Create(ctx, "alice", "another-hash")
	require.ErrorIs(t, err, postgres.ErrLoginTaken)
}

func TestUserRepositoryGetByLoginNotFound(t *testing.T) {
	pool := newTestPool(t)

	_, err := postgres.NewUserRepository(pool).GetByLogin(context.Background(), "nobody")
	require.ErrorIs(t, err, postgres.ErrUserNotFound)
}

func TestOrderRepositoryCreateAndListByUser(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, userID, "12345678903"))
	require.NoError(t, repo.Create(ctx, userID, "79927398713"))

	orders, err := repo.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, orders, 2)

	assert.Equal(t, "79927398713", orders[0].Number, "newest first")
	assert.Equal(t, "12345678903", orders[1].Number)

	assert.Equal(t, models.OrderStatusNew, orders[0].Status)
	assert.Nil(t, orders[0].Accrual)
	assert.Equal(t, userID, orders[0].UserID)
	assert.False(t, orders[0].UploadedAt.IsZero())
}

func TestOrderRepositoryCreateRejectsDuplicates(t *testing.T) {
	pool := newTestPool(t)
	alice := createUser(t, pool, "alice")
	bob := createUser(t, pool, "bob")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, alice, "12345678903"))

	require.ErrorIs(t, repo.Create(ctx, alice, "12345678903"), postgres.ErrOrderAlreadyUploaded)
	require.ErrorIs(t, repo.Create(ctx, bob, "12345678903"), postgres.ErrOrderOwnedByAnother)
}

func TestOrderRepositoryUpdateStatusStoresAccrualExactly(t *testing.T) {
	tests := []struct {
		name    string
		accrual points.Points
		stored  string
	}{
		{name: "two decimals", accrual: 72998, stored: "729.98"},
		{name: "one decimal", accrual: 50050, stored: "500.50"},
		{name: "whole points", accrual: 4200, stored: "42.00"},
		{name: "single hundredth", accrual: 1, stored: "0.01"},
		{name: "zero", accrual: 0, stored: "0.00"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pool := newTestPool(t)
			userID := createUser(t, pool, "alice")
			repo := postgres.NewOrderRepository(pool)
			ctx := context.Background()

			require.NoError(t, repo.Create(ctx, userID, "12345678903"))
			require.NoError(t, repo.UpdateStatus(ctx, "12345678903", models.OrderStatusProcessed, &tt.accrual))

			stored := rawAccrual(t, pool, "12345678903")
			require.NotNil(t, stored)
			assert.Equal(t, tt.stored, *stored, "NUMERIC(12,2) column holds the exact decimal")

			orders, err := repo.ListByUser(ctx, userID)
			require.NoError(t, err)
			require.Len(t, orders, 1)

			assert.Equal(t, models.OrderStatusProcessed, orders[0].Status)
			require.NotNil(t, orders[0].Accrual)
			assert.Equal(t, tt.accrual, *orders[0].Accrual, "round trip is exact")
		})
	}
}

func TestOrderRepositoryUpdateStatusWithoutAccrual(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, userID, "12345678903"))
	require.NoError(t, repo.UpdateStatus(ctx, "12345678903", models.OrderStatusInvalid, nil))

	assert.Nil(t, rawAccrual(t, pool, "12345678903"), "nil accrual stays NULL")

	orders, err := repo.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, orders, 1)

	assert.Equal(t, models.OrderStatusInvalid, orders[0].Status)
	assert.Nil(t, orders[0].Accrual)
}

func TestOrderRepositoryListPendingSkipsFinishedOrders(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	accrual := points.Points(100)

	require.NoError(t, repo.Create(ctx, userID, "1000"))

	require.NoError(t, repo.Create(ctx, userID, "2000"))
	require.NoError(t, repo.UpdateStatus(ctx, "2000", models.OrderStatusProcessing, nil))

	require.NoError(t, repo.Create(ctx, userID, "3000"))
	require.NoError(t, repo.UpdateStatus(ctx, "3000", models.OrderStatusProcessed, &accrual))

	require.NoError(t, repo.Create(ctx, userID, "4000"))
	require.NoError(t, repo.UpdateStatus(ctx, "4000", models.OrderStatusInvalid, nil))

	pending, err := repo.ListPending(ctx, 10)
	require.NoError(t, err)

	numbers := make([]string, 0, len(pending))
	for _, order := range pending {
		numbers = append(numbers, order.Number)
	}
	assert.ElementsMatch(t, []string{"1000", "2000"}, numbers, "only NEW and PROCESSING are polled")
}

func TestOrderRepositoryListPendingRespectsLimit(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	for _, number := range []string{"1000", "2000", "3000"} {
		require.NoError(t, repo.Create(ctx, userID, number))
	}

	pending, err := repo.ListPending(ctx, 2)
	require.NoError(t, err)
	assert.Len(t, pending, 2)
}

func TestOrderRepositoryMarkPolledMovesOrderToBackOfQueue(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	repo := postgres.NewOrderRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Create(ctx, userID, "1000"))
	require.NoError(t, repo.Create(ctx, userID, "2000"))

	pending, err := repo.ListPending(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 2)
	assert.Equal(t, "1000", pending[0].Number, "never polled orders come first, oldest upload first")

	require.NoError(t, repo.MarkPolled(ctx, "1000"))

	pending, err = repo.ListPending(ctx, 10)
	require.NoError(t, err)
	require.Len(t, pending, 2)
	assert.Equal(t, "2000", pending[0].Number, "the polled order yields its place")
	assert.Equal(t, "1000", pending[1].Number)
}

func TestBalanceRepositoryGetForUserWithoutOrders(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), userID)
	require.NoError(t, err, "a user with no orders must not look like a missing row")

	assert.Equal(t, points.Points(0), balance.Current)
	assert.Equal(t, points.Points(0), balance.Withdrawn)
}

func TestBalanceRepositoryGetSumsAccrualsExactly(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	accrueOrder(t, pool, userID, "1000", 72998)
	accrueOrder(t, pool, userID, "2000", 1)
	accrueOrder(t, pool, userID, "3000", 50050)

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), userID)
	require.NoError(t, err)

	assert.Equal(t, points.Points(123049), balance.Current, "729.98 + 0.01 + 500.50 = 1230.49")
	assert.Equal(t, points.Points(0), balance.Withdrawn)
}

func TestBalanceRepositoryGetIgnoresOtherUsers(t *testing.T) {
	pool := newTestPool(t)
	alice := createUser(t, pool, "alice")
	bob := createUser(t, pool, "bob")

	accrueOrder(t, pool, alice, "1000", 10000)
	accrueOrder(t, pool, bob, "2000", 55555)

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), alice)
	require.NoError(t, err)
	assert.Equal(t, points.Points(10000), balance.Current)
}

func TestBalanceRepositoryWithdrawSuccess(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "1000", 72998)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Withdraw(ctx, userID, "2000", 10050))

	balance, err := repo.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(62948), balance.Current, "729.98 - 100.50 = 629.48")
	assert.Equal(t, points.Points(10050), balance.Withdrawn)

	withdrawals, err := repo.ListWithdrawals(ctx, userID)
	require.NoError(t, err)
	require.Len(t, withdrawals, 1)
	assert.Equal(t, "2000", withdrawals[0].OrderNumber)
	assert.Equal(t, points.Points(10050), withdrawals[0].Sum)
	assert.Equal(t, userID, withdrawals[0].UserID)
	assert.False(t, withdrawals[0].ProcessedAt.IsZero())
}

func TestBalanceRepositoryWithdrawExactBalanceIsAllowed(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "1000", 72998)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Withdraw(ctx, userID, "2000", 72998), "spending the whole balance is allowed")

	balance, err := repo.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(0), balance.Current)
}

func TestBalanceRepositoryWithdrawInsufficientFundsInsertsNothing(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "1000", 10000)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	require.ErrorIs(t, repo.Withdraw(ctx, userID, "2000", 10001), postgres.ErrInsufficientFunds)

	assert.Zero(t, countWithdrawals(t, pool), "a rejected withdrawal must leave no row behind")

	balance, err := repo.Get(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(10000), balance.Current)
	assert.Equal(t, points.Points(0), balance.Withdrawn)
}

func TestBalanceRepositoryWithdrawRejectsRepeatedOrder(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "1000", 50000)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Withdraw(ctx, userID, "2000", 100))
	require.ErrorIs(t, repo.Withdraw(ctx, userID, "2000", 100), postgres.ErrWithdrawalAlreadyRegistered)

	assert.Equal(t, 1, countWithdrawals(t, pool))
}

func TestBalanceRepositoryKeepsPrecisionOverManyWithdrawals(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "seed", 72998)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	const withdrawals = 12
	for i := range withdrawals {
		require.NoError(t, repo.Withdraw(ctx, userID, "order-"+strconv.Itoa(i), 1))
	}

	balance, err := repo.Get(ctx, userID)
	require.NoError(t, err)

	assert.Equal(t, points.Points(72986), balance.Current, "729.98 - 12 * 0.01 = 729.86, with no drift")
	assert.Equal(t, points.Points(withdrawals), balance.Withdrawn, "0.12 withdrawn in total")
}

func TestBalanceRepositoryListWithdrawalsNewestFirst(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")
	accrueOrder(t, pool, userID, "seed", 50000)

	repo := postgres.NewBalanceRepository(pool)
	ctx := context.Background()

	require.NoError(t, repo.Withdraw(ctx, userID, "1000", 100))
	require.NoError(t, repo.Withdraw(ctx, userID, "2000", 200))
	require.NoError(t, repo.Withdraw(ctx, userID, "3000", 300))

	withdrawals, err := repo.ListWithdrawals(ctx, userID)
	require.NoError(t, err)
	require.Len(t, withdrawals, 3)

	for i := 1; i < len(withdrawals); i++ {
		assert.False(t, withdrawals[i-1].ProcessedAt.Before(withdrawals[i].ProcessedAt),
			"withdrawals are ordered from newest to oldest")
	}
}

func TestBalanceRepositoryListWithdrawalsEmpty(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	withdrawals, err := postgres.NewBalanceRepository(pool).ListWithdrawals(context.Background(), userID)
	require.NoError(t, err)
	assert.Empty(t, withdrawals)
}
