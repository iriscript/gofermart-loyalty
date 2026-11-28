package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/iriscript/gofermart-loyalty/internal/auth"
	"github.com/iriscript/gofermart-loyalty/internal/configs"
	"github.com/iriscript/gofermart-loyalty/internal/handlers"
	"github.com/iriscript/gofermart-loyalty/internal/infra/httpclient"
	"github.com/iriscript/gofermart-loyalty/internal/infra/logger"
	"github.com/iriscript/gofermart-loyalty/internal/middleware"
	"github.com/iriscript/gofermart-loyalty/internal/router"
	"github.com/iriscript/gofermart-loyalty/internal/services"
	"github.com/iriscript/gofermart-loyalty/internal/storage/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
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
	pool   *pgxpool.Pool
}

func New(cfg *configs.Configuration) (Server, error) {
	logger.InitLogger(cfg)

	if cfg.UsesDefaultJWTSecret {
		log.Warn().Msg("JWT_SECRET is not set, using built-in development secret")
	}

	if err := httpclient.InitScoringSystemClient(cfg); err != nil {
		log.Err(err).Msg("failed to init resty client")
		return nil, err
	}
	log.Info().Msg("resty client initialized successfully")

	if err := postgres.RunMigrations(cfg.Server.DatabaseURI); err != nil {
		log.Err(err).Msg("failed to apply migrations")
		return nil, err
	}
	log.Info().Msg("migrations applied successfully")

	pool, err := postgres.NewPool(context.Background(), cfg.Server.DatabaseURI)
	if err != nil {
		log.Err(err).Msg("failed to init database pool")
		return nil, err
	}
	log.Info().Msg("database pool initialized successfully")

	tokens := auth.NewTokenManager(cfg.Server.JWTSecret, cfg.Server.JWTTTL)
	userService := services.NewUserService(postgres.NewUserRepository(pool), tokens)
	orderService := services.NewOrderService(postgres.NewOrderRepository(pool))
	balanceService := services.NewBalanceService(postgres.NewBalanceRepository(pool))

	handler := router.InitRouter(router.Handlers{
		User:    handlers.NewUserHandler(userService),
		Order:   handlers.NewOrderHandler(orderService),
		Balance: handlers.NewBalanceHandler(balanceService),
		Auth:    middleware.Auth(tokens),
	})

	httpServer := &http.Server{
		Addr:    cfg.Server.RunAddress,
		Handler: handler,
	}

	return &server{
		config: cfg,
		srv:    httpServer,
		pool:   pool,
	}, nil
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

	if s.pool != nil {
		s.pool.Close()
		log.Info().Msg("database pool closed")
	}

	if err := httpclient.CloseScoringSystemClient(); err != nil {
		log.Warn().Err(err).Msg("failed to close scoring system client")
	} else {
		log.Info().Msg("scoring system client closed")
	}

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
