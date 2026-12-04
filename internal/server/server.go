// Package server wires the service dependencies together and owns its lifecycle.
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/go-resty/resty/v2"
	"github.com/iriscript/gofermart-loyalty/internal/accrual"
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
	"github.com/rs/zerolog/log"
)

// Server is a running loyalty service that can be started and stopped.
type Server interface {
	Start() <-chan error
	Stop() error
}

type server struct {
	config       *configs.Configuration
	srv          *http.Server
	pool         *pgxpool.Pool
	scoring      *resty.Client
	worker       *accrual.Worker
	workerCancel context.CancelFunc
	workerDone   chan struct{}
}

// New applies migrations, opens the database pool and assembles the HTTP server and accrual worker.
func New(cfg *configs.Configuration) (Server, error) {
	logger.InitLogger(cfg)

	if cfg.UsesDefaultJWTSecret {
		log.Warn().Msg("JWT_SECRET is not set, using built-in development secret")
	}

	scoring := httpclient.NewScoringSystem(cfg.ScoringSystem.Address, cfg.ScoringSystem.DebugMode, cfg.ScoringSystem.AttemptTimeout)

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
	orderRepo := postgres.NewOrderRepository(pool)
	orderService := services.NewOrderService(orderRepo)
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
		config:  cfg,
		srv:     httpServer,
		pool:    pool,
		scoring: scoring,
		worker:  newAccrualWorker(cfg, scoring, orderRepo),
	}, nil
}

// Start launches the accrual worker and the HTTP server, reporting a fatal server error on the returned channel.
func (s *server) Start() <-chan error {
	ch := make(chan error, 1)

	if s.worker != nil {
		workerCtx, cancel := context.WithCancel(context.Background())
		s.workerCancel = cancel
		s.workerDone = make(chan struct{})

		go func() {
			defer close(s.workerDone)
			s.worker.Run(workerCtx)
		}()
	}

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

// Stop shuts down the HTTP server, the accrual worker and the database pool within the configured timeout.
func (s *server) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), s.config.Server.StopTimeout)
	defer cancel()

	if s.workerCancel != nil {
		s.workerCancel()
	}

	errServer := s.srv.Shutdown(ctx)

	if s.workerDone != nil {
		select {
		case <-s.workerDone:
		case <-ctx.Done():
			log.Warn().Msg("accrual worker did not stop within the shutdown timeout")
		}
	}

	if s.pool != nil {
		s.pool.Close()
		log.Info().Msg("database pool closed")
	}

	if s.scoring != nil {
		s.scoring.GetClient().CloseIdleConnections()
		log.Info().Msg("scoring system client closed")
	}

	if errServer != nil {
		log.Warn().Err(errServer).Msg("server stopped with error")
		return fmt.Errorf("shutdown http server: %w", errServer)
	}

	log.Info().Msg("server stopped")
	return nil
}

func newAccrualWorker(cfg *configs.Configuration, scoring *resty.Client, orders accrual.OrderRepository) *accrual.Worker {
	if cfg.ScoringSystem.Address == "" {
		log.Warn().Msg("ACCRUAL_SYSTEM_ADDRESS is not set, accrual worker is disabled")
		return nil
	}

	return accrual.NewWorker(
		accrual.NewClient(scoring, cfg.ScoringSystem.RetryCount),
		orders,
		accrual.WorkerConfig{
			PollInterval: cfg.ScoringSystem.PollInterval,
			BatchSize:    cfg.ScoringSystem.BatchSize,
			Concurrency:  cfg.ScoringSystem.Concurrency,
			OrderTimeout: cfg.ScoringSystem.OrderTimeout,
		},
	)
}
