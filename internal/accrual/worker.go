package accrual

import (
	"context"
	"errors"
	"time"

	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"
)

// OrderRepository supplies unfinished orders and stores the results of polling.
type OrderRepository interface {
	ListPending(ctx context.Context, limit int) ([]models.Order, error)
	UpdateStatus(ctx context.Context, number string, status models.OrderStatus, accrual *points.Points) error
	MarkPolled(ctx context.Context, number string) error
}

const defaultOrderTimeout = 5 * time.Second

// WorkerConfig tunes how often and how aggressively the accrual system is polled.
type WorkerConfig struct {
	PollInterval time.Duration
	BatchSize    int
	Concurrency  int
	// OrderTimeout bounds polling a single order, including retries, so that a stalled order does not hold a worker slot.
	OrderTimeout time.Duration
}

// Worker keeps order statuses in sync with the accrual system in the background.
type Worker struct {
	client *Client
	orders OrderRepository
	cfg    WorkerConfig
}

// NewWorker returns a Worker polling client for the orders supplied by orders.
func NewWorker(client *Client, orders OrderRepository, cfg WorkerConfig) *Worker {
	if cfg.OrderTimeout <= 0 {
		cfg.OrderTimeout = defaultOrderTimeout
	}

	return &Worker{
		client: client,
		orders: orders,
		cfg:    cfg,
	}
}

// Run polls the accrual system until ctx is cancelled, pausing when the rate limit is hit.
func (w *Worker) Run(ctx context.Context) {
	log.Info().
		Dur("poll_interval", w.cfg.PollInterval).
		Int("batch_size", w.cfg.BatchSize).
		Int("concurrency", w.cfg.Concurrency).
		Dur("order_timeout", w.cfg.OrderTimeout).
		Msg("accrual worker started")

	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("accrual worker stopped")
			return
		case <-ticker.C:
		}

		if retryAfter := w.processBatch(ctx); retryAfter > 0 {
			log.Warn().
				Dur("retry_after", retryAfter).
				Msg("accrual system rate limit exceeded, pausing polling")

			if !sleep(ctx, retryAfter) {
				log.Info().Msg("accrual worker stopped")
				return
			}
		}
	}
}

func (w *Worker) processBatch(ctx context.Context) time.Duration {
	orders, err := w.orders.ListPending(ctx, w.cfg.BatchSize)
	if err != nil {
		if ctx.Err() == nil {
			log.Error().Err(err).Msg("failed to select pending orders")
		}
		return 0
	}
	if len(orders) == 0 {
		return 0
	}

	eg, egCtx := errgroup.WithContext(ctx)
	eg.SetLimit(w.cfg.Concurrency)

	for _, order := range orders {
		eg.Go(func() error {
			return w.processOrder(egCtx, order)
		})
	}

	var rateLimit *TooManyRequestsError
	if err := eg.Wait(); errors.As(err, &rateLimit) {
		return rateLimit.RetryAfter
	}

	return 0
}

func (w *Worker) getOrder(ctx context.Context, number string) (OrderInfo, error) {
	reqCtx, cancel := context.WithTimeout(ctx, w.cfg.OrderTimeout)
	defer cancel()

	return w.client.GetOrder(reqCtx, number)
}

func (w *Worker) processOrder(ctx context.Context, order models.Order) error {
	info, err := w.getOrder(ctx, order.Number)
	if err != nil {
		var rateLimit *TooManyRequestsError
		switch {
		case errors.As(err, &rateLimit):
			return rateLimit
		case errors.Is(err, ErrOrderNotRegistered):
			w.markPolled(ctx, order.Number)
			return nil
		case ctx.Err() != nil:
			return nil
		default:
			log.Error().Err(err).Str("number", order.Number).Msg("failed to poll accrual system")
			w.markPolled(ctx, order.Number)
			return nil
		}
	}

	status, known := mapStatus(info.Status)
	if !known {
		log.Warn().Str("number", order.Number).Str("status", info.Status).Msg("unknown accrual status")
		w.markPolled(ctx, order.Number)
		return nil
	}

	accrual := info.Accrual
	if status != models.OrderStatusProcessed {
		accrual = nil
	}
	if status == order.Status && sameAccrual(accrual, order.Accrual) {
		w.markPolled(ctx, order.Number)
		return nil
	}

	if err := w.orders.UpdateStatus(ctx, order.Number, status, accrual); err != nil {
		if ctx.Err() == nil {
			log.Error().Err(err).Str("number", order.Number).Msg("failed to update order")
		}
		return nil
	}

	event := log.Info().Str("number", order.Number).Str("status", string(status))
	if accrual != nil {
		event = event.Str("accrual", accrual.String())
	}
	event.Msg("order updated from accrual system")

	return nil
}

func (w *Worker) markPolled(ctx context.Context, number string) {
	if err := w.orders.MarkPolled(ctx, number); err != nil && ctx.Err() == nil {
		log.Error().Err(err).Str("number", number).Msg("failed to mark order polled")
	}
}

func mapStatus(status string) (models.OrderStatus, bool) {
	switch status {
	case StatusRegistered, StatusProcessing:
		return models.OrderStatusProcessing, true
	case StatusInvalid:
		return models.OrderStatusInvalid, true
	case StatusProcessed:
		return models.OrderStatusProcessed, true
	default:
		return "", false
	}
}

func sameAccrual(a, b *points.Points) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
