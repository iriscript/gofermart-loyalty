package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToMigrateDSNEmpty(t *testing.T) {
	dsn, err := toMigrateDSN("")
	require.ErrorContains(t, err, "database uri is not configured")
	assert.Empty(t, dsn)
}

func TestToMigrateDSNRewritesScheme(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "postgres scheme",
			dsn:  "postgres://user:pass@localhost:5432/loyalty?sslmode=disable",
			want: "pgx5://user:pass@localhost:5432/loyalty?sslmode=disable",
		},
		{
			name: "postgresql scheme",
			dsn:  "postgresql://user:pass@db:5432/praktikum",
			want: "pgx5://user:pass@db:5432/praktikum",
		},
		{
			name: "already pgx5 scheme",
			dsn:  "pgx5://localhost/loyalty",
			want: "pgx5://localhost/loyalty",
		},
		{
			name: "multiple query params",
			dsn:  "postgres://localhost/loyalty?sslmode=disable&pool_max_conns=10",
			want: "pgx5://localhost/loyalty?sslmode=disable&pool_max_conns=10",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := toMigrateDSN(tt.dsn)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToMigrateDSNParseError(t *testing.T) {
	dsn, err := toMigrateDSN("postgres://localhost/\x7f")
	require.ErrorContains(t, err, "parse database uri")
	assert.Empty(t, dsn)
}

func TestRunMigrationsRequiresDSN(t *testing.T) {
	require.ErrorContains(t, RunMigrations(""), "database uri is not configured")
}

func TestNewPoolRequiresDSN(t *testing.T) {
	pool, err := NewPool(t.Context(), "")
	require.ErrorContains(t, err, "database uri is not configured")
	assert.Nil(t, pool)
}

func TestNewPoolRejectsMalformedDSN(t *testing.T) {
	pool, err := NewPool(t.Context(), "not://a valid dsn at all")
	require.ErrorContains(t, err, "parse database uri")
	assert.Nil(t, pool)
}
