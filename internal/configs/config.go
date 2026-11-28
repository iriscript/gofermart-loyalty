package configs

import (
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Configuration struct {
	Server        ServerSettings
	ScoringSystem ScoringSysIntSettings
}

type ServerSettings struct {
	Port        int           `envconfig:"PORT" default:"8080"`
	StopTimeout time.Duration `envconfig:"STOP_TIMEOUT" default:"5s"`
	LogLevel    string        `envconfig:"LOG_LEVEL" default:"info"`
}

type ScoringSysIntSettings struct {
	DebugMode bool `envconfig:"DEBUG_MODE" default:"false"`
}

func NewConfiguration() (*Configuration, error) {
	var config Configuration
	err := config.ReadEnvVars()
	return &config, err
}

func (c *Configuration) ReadEnvVars() error {
	err := envconfig.Process("SERVER", &c.Server)
	return err
}
