// Package logger configures the global application logger.
package logger

import (
	"strings"

	"github.com/iriscript/gofermart-loyalty/internal/configs"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// InitLogger sets the global log level from configuration, falling back to info when it is invalid.
func InitLogger(cfg *configs.Configuration) {
	lvl, err := zerolog.ParseLevel(strings.ToLower(cfg.Server.LogLevel))
	if err != nil {
		log.Warn().Err(err).Msg("invalid log level")
		lvl = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(lvl)
	log.Info().Str("log_level", lvl.String()).Msg("logger initialized")
}
