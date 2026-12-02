package configs

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var allEnvVars = []string{
	"RUN_ADDRESS",
	"DATABASE_URI",
	"STOP_TIMEOUT",
	"LOG_LEVEL",
	"JWT_SECRET",
	"JWT_TTL",
	"ACCRUAL_SYSTEM_ADDRESS",
	"DEBUG_MODE",
	"ACCRUAL_POLL_INTERVAL",
	"ACCRUAL_BATCH_SIZE",
	"ACCRUAL_CONCURRENCY",
	"ACCRUAL_ATTEMPT_TIMEOUT",
	"ACCRUAL_ORDER_TIMEOUT",
	"ACCRUAL_RETRY_COUNT",
}

func unsetEnvVars(t *testing.T) {
	t.Helper()

	for _, name := range allEnvVars {
		value, ok := os.LookupEnv(name)
		if !ok {
			continue
		}

		require.NoError(t, os.Unsetenv(name))

		t.Cleanup(func() {
			require.NoError(t, os.Setenv(name, value))
		})
	}
}

func TestParseFlagsDefaults(t *testing.T) {
	var config Configuration

	require.NoError(t, config.ParseFlags("test", nil))

	assert.Equal(t, defaultRunAddress, config.Server.RunAddress)
	assert.Empty(t, config.Server.DatabaseURI)
	assert.Empty(t, config.ScoringSystem.Address)
}

func TestParseFlagsValues(t *testing.T) {
	var config Configuration

	args := []string{
		"-a", "0.0.0.0:9090",
		"-d", "postgres://user:pass@localhost:5432/loyalty",
		"-r", "http://localhost:8081",
	}
	require.NoError(t, config.ParseFlags("test", args))

	assert.Equal(t, "0.0.0.0:9090", config.Server.RunAddress)
	assert.Equal(t, "postgres://user:pass@localhost:5432/loyalty", config.Server.DatabaseURI)
	assert.Equal(t, "http://localhost:8081", config.ScoringSystem.Address)
}

func TestParseFlagsUnknownFlag(t *testing.T) {
	var config Configuration

	require.Error(t, config.ParseFlags("test", []string{"-unknown", "value"}))
}

func TestReadEnvVarsDefaults(t *testing.T) {
	unsetEnvVars(t)

	var config Configuration
	require.NoError(t, config.ReadEnvVars())

	assert.Empty(t, config.Server.RunAddress)
	assert.Empty(t, config.Server.DatabaseURI)
	assert.Equal(t, 5*time.Second, config.Server.StopTimeout)
	assert.Equal(t, "info", config.Server.LogLevel)
	assert.Empty(t, config.Server.JWTSecret)
	assert.Equal(t, 24*time.Hour, config.Server.JWTTTL)
	assert.Empty(t, config.ScoringSystem.Address)
	assert.False(t, config.ScoringSystem.DebugMode)
	assert.Equal(t, time.Second, config.ScoringSystem.PollInterval)
	assert.Equal(t, 20, config.ScoringSystem.BatchSize)
	assert.Equal(t, 4, config.ScoringSystem.Concurrency)
	assert.Equal(t, 2*time.Second, config.ScoringSystem.AttemptTimeout)
	assert.Equal(t, 5*time.Second, config.ScoringSystem.OrderTimeout)
	assert.Equal(t, 3, config.ScoringSystem.RetryCount)
}

func TestReadEnvVarsKeepsFlagValuesWhenUnset(t *testing.T) {
	unsetEnvVars(t)

	var config Configuration
	require.NoError(t, config.ParseFlags("test", []string{"-a", "flagaddr:9999", "-r", "http://flag-accrual"}))
	require.NoError(t, config.ReadEnvVars())

	assert.Equal(t, "flagaddr:9999", config.Server.RunAddress)
	assert.Equal(t, "http://flag-accrual", config.ScoringSystem.Address)
}

func TestReadEnvVarsValues(t *testing.T) {
	unsetEnvVars(t)

	t.Setenv("RUN_ADDRESS", "127.0.0.1:7070")
	t.Setenv("DATABASE_URI", "postgres://localhost/loyalty")
	t.Setenv("STOP_TIMEOUT", "15s")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("JWT_SECRET", "super-secret")
	t.Setenv("JWT_TTL", "2h")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "http://accrual:8081")
	t.Setenv("DEBUG_MODE", "true")
	t.Setenv("ACCRUAL_POLL_INTERVAL", "250ms")
	t.Setenv("ACCRUAL_BATCH_SIZE", "50")
	t.Setenv("ACCRUAL_CONCURRENCY", "8")
	t.Setenv("ACCRUAL_ATTEMPT_TIMEOUT", "750ms")
	t.Setenv("ACCRUAL_ORDER_TIMEOUT", "30s")
	t.Setenv("ACCRUAL_RETRY_COUNT", "0")

	var config Configuration
	require.NoError(t, config.ReadEnvVars())

	assert.Equal(t, "127.0.0.1:7070", config.Server.RunAddress)
	assert.Equal(t, "postgres://localhost/loyalty", config.Server.DatabaseURI)
	assert.Equal(t, 15*time.Second, config.Server.StopTimeout)
	assert.Equal(t, "debug", config.Server.LogLevel)
	assert.Equal(t, "super-secret", config.Server.JWTSecret)
	assert.Equal(t, 2*time.Hour, config.Server.JWTTTL)
	assert.Equal(t, "http://accrual:8081", config.ScoringSystem.Address)
	assert.True(t, config.ScoringSystem.DebugMode)
	assert.Equal(t, 250*time.Millisecond, config.ScoringSystem.PollInterval)
	assert.Equal(t, 50, config.ScoringSystem.BatchSize)
	assert.Equal(t, 8, config.ScoringSystem.Concurrency)
	assert.Equal(t, 750*time.Millisecond, config.ScoringSystem.AttemptTimeout)
	assert.Equal(t, 30*time.Second, config.ScoringSystem.OrderTimeout)
	assert.Zero(t, config.ScoringSystem.RetryCount)
}

func TestReadEnvVarsInvalidValues(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "jwt ttl", key: "JWT_TTL", value: "notaduration"},
		{name: "stop timeout", key: "STOP_TIMEOUT", value: "later"},
		{name: "poll interval", key: "ACCRUAL_POLL_INTERVAL", value: "sometimes"},
		{name: "batch size", key: "ACCRUAL_BATCH_SIZE", value: "many"},
		{name: "concurrency", key: "ACCRUAL_CONCURRENCY", value: "lots"},
		{name: "attempt timeout", key: "ACCRUAL_ATTEMPT_TIMEOUT", value: "quickly"},
		{name: "order timeout", key: "ACCRUAL_ORDER_TIMEOUT", value: "eventually"},
		{name: "retry count", key: "ACCRUAL_RETRY_COUNT", value: "thrice"},
		{name: "debug mode", key: "DEBUG_MODE", value: "maybe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unsetEnvVars(t)
			t.Setenv(tt.key, tt.value)

			var config Configuration
			require.Error(t, config.ReadEnvVars())
		})
	}
}

func TestReadEnvVarsOverridesFlags(t *testing.T) {
	unsetEnvVars(t)

	t.Setenv("RUN_ADDRESS", "envaddr:1234")
	t.Setenv("DATABASE_URI", "postgres://env/loyalty")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "http://env-accrual")

	var config Configuration
	require.NoError(t, config.ParseFlags("test", []string{
		"-a", "flagaddr:9999",
		"-d", "postgres://flag/loyalty",
		"-r", "http://flag-accrual",
	}))
	require.NoError(t, config.ReadEnvVars())

	assert.Equal(t, "envaddr:1234", config.Server.RunAddress)
	assert.Equal(t, "postgres://env/loyalty", config.Server.DatabaseURI)
	assert.Equal(t, "http://env-accrual", config.ScoringSystem.Address)
}

func TestEmptyEnvVarsWipeFlagValues(t *testing.T) {
	unsetEnvVars(t)

	t.Setenv("RUN_ADDRESS", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")

	var config Configuration
	require.NoError(t, config.ParseFlags("test", []string{"-a", "flagaddr:9999", "-r", "http://flag-accrual"}))
	require.NoError(t, config.ReadEnvVars())

	assert.Empty(t, config.Server.RunAddress)
	assert.Empty(t, config.ScoringSystem.Address)
}
