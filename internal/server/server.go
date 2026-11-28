package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/iriscript/gofermart-loyalty/internal/configs"
	"github.com/iriscript/gofermart-loyalty/internal/infra/httpclient"
	"github.com/iriscript/gofermart-loyalty/internal/infra/logger"
	"github.com/iriscript/gofermart-loyalty/internal/router"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"
)

type Server interface {
	Start() <-chan error
	Stop() error
}

type server struct {
	config *configs.Configuration
	srv    *http.Server
}

func New(cfg *configs.Configuration) (s Server, err error) {
	logger.InitLogger(cfg)

	err = httpclient.InitScoringSystemClient(cfg)
	if err != nil {
		log.Err(err).Msg("failed to init resty client")
		return nil, err
	}
	log.Info().Msg("resty client initialized successfully")

	handler := router.InitRouter(cfg)
	portStr := ":" + strconv.Itoa(cfg.Server.Port)
	httpServer := &http.Server{
		Addr:    portStr,
		Handler: handler,
	}

	return &server{
		config: cfg,
		srv:    httpServer,
	}, err
}

func (s *server) Start() <-chan error {
	ch := make(chan error, 1)

	log.Info().
		Str("addr", s.srv.Addr).
		Msg("starting HTTP server")

	go func() {
		if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("http server stopped")
			ch <- err
		}
	}()

	return ch
}

func (s *server) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), s.config.Server.StopTimeout)
	defer cancel()

	eg, ctx := errgroup.WithContext(ctx)

	var (
		errServer error
	)

	eg.Go(func() error {
		errServer = s.srv.Shutdown(ctx)
		return errServer
	})

	_ = eg.Wait()

	if errServer != nil {
		log.Warn().Dict(
			"errors", zerolog.Dict().
				Str("http_server", errServer.Error()),
		).
			Msg("server stopped with error")

		return &StopServerError{
			StopServerError: errServer,
		}
	}

	log.Info().Msg("server stopped")
	return nil
}
