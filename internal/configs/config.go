// Package configs reads the service configuration from command-line flags and environment variables.
package configs

import (
	"flag"
	"os"
	"time"

	"github.com/kelseyhightower/envconfig"
)

const defaultRunAddress = "localhost:8080"

const devJWTSecret = "dev-insecure-jwt-secret-change-me"

// Configuration is the full service configuration.
type Configuration struct {
	Server               ServerSettings
	ScoringSystem        ScoringSysIntSettings
	UsesDefaultJWTSecret bool
}

// ServerSettings configures the HTTP server, database connection and authentication.
type ServerSettings struct {
	RunAddress  string        `envconfig:"RUN_ADDRESS"`
	DatabaseURI string        `envconfig:"DATABASE_URI"`
	StopTimeout time.Duration `envconfig:"STOP_TIMEOUT" default:"5s"`
	LogLevel    string        `envconfig:"LOG_LEVEL" default:"info"`
	JWTSecret   string        `envconfig:"JWT_SECRET"`
	JWTTTL      time.Duration `envconfig:"JWT_TTL" default:"24h"`
}

// ScoringSysIntSettings configures the integration with the external accrual system.
type ScoringSysIntSettings struct {
	Address      string        `envconfig:"ACCRUAL_SYSTEM_ADDRESS"`
	DebugMode    bool          `envconfig:"DEBUG_MODE" default:"false"`
	PollInterval time.Duration `envconfig:"ACCRUAL_POLL_INTERVAL" default:"1s"`
	BatchSize    int           `envconfig:"ACCRUAL_BATCH_SIZE" default:"20"`
	Concurrency  int           `envconfig:"ACCRUAL_CONCURRENCY" default:"4"`
	// AttemptTimeout bounds a single HTTP attempt against the accrual system.
	AttemptTimeout time.Duration `envconfig:"ACCRUAL_ATTEMPT_TIMEOUT" default:"2s"`
	// OrderTimeout bounds polling one order, including retries and the pauses between them.
	OrderTimeout time.Duration `envconfig:"ACCRUAL_ORDER_TIMEOUT" default:"5s"`
	// RetryCount is how many times a failed request is repeated; zero disables retries.
	RetryCount int `envconfig:"ACCRUAL_RETRY_COUNT" default:"3"`
}

// NewConfiguration reads the configuration from the process arguments and environment, falling back to a development JWT secret when none is set.
func NewConfiguration() (*Configuration, error) {
	var config Configuration

	if err := config.ParseFlags(os.Args[0], os.Args[1:]); err != nil {
		return nil, err
	}
	if err := config.ReadEnvVars(); err != nil {
		return nil, err
	}

	config.UsesDefaultJWTSecret = config.Server.JWTSecret == ""
	if config.UsesDefaultJWTSecret {
		config.Server.JWTSecret = devJWTSecret
	}

	return &config, nil
}

// ParseFlags fills the run address, database URI and accrual address from args.
func (c *Configuration) ParseFlags(name string, args []string) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)

	fs.StringVar(&c.Server.RunAddress, "a", defaultRunAddress, "address and port to run server")
	fs.StringVar(&c.Server.DatabaseURI, "d", "", "database connection URI")
	fs.StringVar(&c.ScoringSystem.Address, "r", "", "accrual system address")

	return fs.Parse(args)
}

// ReadEnvVars overrides the configuration with environment variables and applies defaults.
func (c *Configuration) ReadEnvVars() error {
	if err := envconfig.Process("", &c.Server); err != nil {
		return err
	}
	return envconfig.Process("", &c.ScoringSystem)
}
