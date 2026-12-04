package integration

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const postgresImage = "postgres:17-alpine"

var (
	dbOnce sync.Once
	dbDSN  string
	dbErr  error
	dbStop func()
)

// TestMain terminates the shared PostgreSQL container once every test has finished.
func TestMain(m *testing.M) {
	code := m.Run()

	if dbStop != nil {
		dbStop()
	}

	os.Exit(code)
}

func startPostgres() {
	ctx := context.Background()

	container, err := tcpostgres.Run(ctx, postgresImage,
		tcpostgres.WithDatabase("loyalty"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		dbErr = err
		return
	}

	dbStop = func() {
		_ = container.Terminate(context.Background())
	}

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		dbErr = err
		return
	}

	if err := postgres.RunMigrations(dsn); err != nil {
		dbErr = err
		return
	}

	dbDSN = dsn
}

func testDSN(t *testing.T) string {
	t.Helper()

	testcontainers.SkipIfProviderIsNotHealthy(t)

	dbOnce.Do(startPostgres)
	require.NoError(t, dbErr, "start postgres container")

	return dbDSN
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := postgres.NewPool(context.Background(), testDSN(t))
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	_, err = pool.Exec(context.Background(), `TRUNCATE withdrawals, orders, users RESTART IDENTITY CASCADE`)
	require.NoError(t, err)

	return pool
}

func createUser(t *testing.T, pool *pgxpool.Pool, login string) int64 {
	t.Helper()

	id, err := postgres.NewUserRepository(pool).Create(context.Background(), login, "password-hash")
	require.NoError(t, err)

	return id
}

func accrueOrder(t *testing.T, pool *pgxpool.Pool, userID int64, number string, amount points.Points) {
	t.Helper()

	orders := postgres.NewOrderRepository(pool)
	require.NoError(t, orders.Create(context.Background(), userID, number))
	require.NoError(t, orders.UpdateStatus(context.Background(), number, models.OrderStatusProcessed, &amount))
}

func countWithdrawals(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()

	var count int
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM withdrawals`).Scan(&count))

	return count
}

func rawAccrual(t *testing.T, pool *pgxpool.Pool, number string) *string {
	t.Helper()

	var accrual *string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT accrual::text FROM orders WHERE number = $1`, number).Scan(&accrual))

	return accrual
}
