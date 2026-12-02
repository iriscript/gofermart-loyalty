package integration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/iriscript/gofermart-loyalty/internal/accrual"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	waitFor  = 10 * time.Second
	waitTick = 25 * time.Millisecond
)

func startWorker(t *testing.T, pool *pgxpool.Pool, handler http.HandlerFunc, retryCount int) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	worker := accrual.NewWorker(
		accrual.NewClient(resty.New().SetBaseURL(server.URL), retryCount),
		postgres.NewOrderRepository(pool),
		accrual.WorkerConfig{
			PollInterval: 20 * time.Millisecond,
			BatchSize:    20,
			Concurrency:  4,
			OrderTimeout: 2 * time.Second,
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	t.Cleanup(func() {
		cancel()

		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("accrual worker did not stop")
		}
	})
}

func findOrder(pool *pgxpool.Pool, userID int64, number string) (models.Order, bool) {
	orders, err := postgres.NewOrderRepository(pool).ListByUser(context.Background(), userID)
	if err != nil {
		return models.Order{}, false
	}

	for _, order := range orders {
		if order.Number == number {
			return order, true
		}
	}

	return models.Order{}, false
}

func hasStatus(pool *pgxpool.Pool, userID int64, number string, status models.OrderStatus) func() bool {
	return func() bool {
		order, ok := findOrder(pool, userID, number)

		return ok && order.Status == status
	}
}

func orderFromDB(t *testing.T, pool *pgxpool.Pool, userID int64, number string) models.Order {
	t.Helper()

	order, ok := findOrder(pool, userID, number)
	require.True(t, ok, "order %s not found", number)

	return order
}

func respondProcessed(number string, accrualJSON string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"` + number + `","status":"PROCESSED","accrual":` + accrualJSON + `}`))
	}
}

func TestWorkerStoresAccrualFromExternalService(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	const number = "12345678903"
	require.NoError(t, postgres.NewOrderRepository(pool).Create(context.Background(), userID, number))

	startWorker(t, pool, respondProcessed(number, "729.98"), 3)

	require.Eventually(t, hasStatus(pool, userID, number, models.OrderStatusProcessed),
		waitFor, waitTick, "worker should carry the accrual into the database")

	order := orderFromDB(t, pool, userID, number)
	require.NotNil(t, order.Accrual)
	assert.Equal(t, points.Points(72998), *order.Accrual, "729.98 survives the external service exactly")

	stored := rawAccrual(t, pool, number)
	require.NotNil(t, stored)
	assert.Equal(t, "729.98", *stored)

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(72998), balance.Current, "the accrual shows up in the balance")
}

func TestWorkerRecoversFromServerErrors(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	const number = "12345678903"
	require.NoError(t, postgres.NewOrderRepository(pool).Create(context.Background(), userID, number))

	var calls atomic.Int64
	processed := respondProcessed(number, "500.5")

	startWorker(t, pool, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		processed(w, r)
	}, 3)

	require.Eventually(t, hasStatus(pool, userID, number, models.OrderStatusProcessed),
		waitFor, waitTick, "retries should ride out a brief outage")

	order := orderFromDB(t, pool, userID, number)
	require.NotNil(t, order.Accrual)
	assert.Equal(t, points.Points(50050), *order.Accrual)
	assert.GreaterOrEqual(t, calls.Load(), int64(3), "the first two attempts failed")
}

func TestWorkerKeepsOrderPendingWhileRateLimited(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	const number = "12345678903"
	require.NoError(t, postgres.NewOrderRepository(pool).Create(context.Background(), userID, number))

	var calls atomic.Int64

	startWorker(t, pool, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
	}, 3)

	require.Eventually(t, func() bool {
		return calls.Load() > 0
	}, waitFor, waitTick, "worker should reach the accrual system")

	assert.Equal(t, models.OrderStatusNew, orderFromDB(t, pool, userID, number).Status,
		"a rate limited order keeps its status")

	pending, err := postgres.NewOrderRepository(pool).ListPending(context.Background(), 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, number, pending[0].Number, "the order stays at the head of the queue")
}

func TestWorkerMarksInvalidOrder(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	const number = "12345678903"
	require.NoError(t, postgres.NewOrderRepository(pool).Create(context.Background(), userID, number))

	startWorker(t, pool, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"` + number + `","status":"INVALID"}`))
	}, 3)

	require.Eventually(t, hasStatus(pool, userID, number, models.OrderStatusInvalid),
		waitFor, waitTick, "worker should mark the order invalid")

	order := orderFromDB(t, pool, userID, number)
	assert.Nil(t, order.Accrual, "an invalid order earns nothing")

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(0), balance.Current)
}

func TestWorkerLeavesUnregisteredOrderPending(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	const number = "12345678903"
	require.NoError(t, postgres.NewOrderRepository(pool).Create(context.Background(), userID, number))

	var calls atomic.Int64

	startWorker(t, pool, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}, 3)

	require.Eventually(t, func() bool {
		return calls.Load() >= 2
	}, waitFor, waitTick, "an unknown order is polled again on the next tick")

	assert.Equal(t, models.OrderStatusNew, orderFromDB(t, pool, userID, number).Status)
}

func TestWorkerProcessesSeveralOrders(t *testing.T) {
	pool := newTestPool(t)
	userID := createUser(t, pool, "alice")

	numbers := []string{"1000", "2000", "3000", "4000", "5000"}

	orders := postgres.NewOrderRepository(pool)
	for _, number := range numbers {
		require.NoError(t, orders.Create(context.Background(), userID, number))
	}

	startWorker(t, pool, func(w http.ResponseWriter, r *http.Request) {
		number := r.URL.Path[len("/api/orders/"):]

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"` + number + `","status":"PROCESSED","accrual":10.01}`))
	}, 3)

	require.Eventually(t, func() bool {
		pending, err := orders.ListPending(context.Background(), 10)

		return err == nil && len(pending) == 0
	}, waitFor, waitTick, "every order should reach a final status")

	balance, err := postgres.NewBalanceRepository(pool).Get(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, points.Points(5005), balance.Current, "5 * 10.01 = 50.05, with no drift")
}
