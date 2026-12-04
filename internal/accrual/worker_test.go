package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/iriscript/gofermart-loyalty/internal/models"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type statusUpdate struct {
	number  string
	status  models.OrderStatus
	accrual *points.Points
}

type fakeOrderRepo struct {
	mu sync.Mutex

	pending     []models.Order
	pendingErr  error
	updateErr   error
	markErr     error
	listCalls   int
	gotLimit    int
	updates     []statusUpdate
	markedNumbs []string
	onList      func(call int)
}

func (r *fakeOrderRepo) ListPending(_ context.Context, limit int) ([]models.Order, error) {
	r.mu.Lock()
	r.listCalls++
	r.gotLimit = limit
	call := r.listCalls
	onList := r.onList
	pending := r.pending
	err := r.pendingErr
	r.mu.Unlock()

	if onList != nil {
		onList(call)
	}

	return pending, err
}

func (r *fakeOrderRepo) UpdateStatus(_ context.Context, number string, status models.OrderStatus, accrual *points.Points) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.updates = append(r.updates, statusUpdate{number: number, status: status, accrual: accrual})

	return r.updateErr
}

func (r *fakeOrderRepo) MarkPolled(_ context.Context, number string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.markedNumbs = append(r.markedNumbs, number)

	return r.markErr
}

func (r *fakeOrderRepo) snapshot() ([]statusUpdate, []string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	updates := make([]statusUpdate, len(r.updates))
	copy(updates, r.updates)

	marked := make([]string, len(r.markedNumbs))
	copy(marked, r.markedNumbs)

	return updates, marked, r.listCalls
}

func newTestWorker(t *testing.T, repo OrderRepository, handler http.HandlerFunc) *Worker {
	t.Helper()

	return newConfiguredTestWorker(t, repo, handler, 0, WorkerConfig{
		PollInterval: 10 * time.Millisecond,
		BatchSize:    20,
		Concurrency:  4,
	})
}

func newConfiguredTestWorker(t *testing.T, repo OrderRepository, handler http.HandlerFunc, retryCount int, cfg WorkerConfig) *Worker {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewWorker(NewClient(resty.New().SetBaseURL(server.URL), retryCount), repo, cfg)
}

func respondJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}
}

func TestMapStatus(t *testing.T) {
	tests := []struct {
		raw       string
		want      models.OrderStatus
		wantKnown bool
	}{
		{raw: StatusRegistered, want: models.OrderStatusProcessing, wantKnown: true},
		{raw: StatusProcessing, want: models.OrderStatusProcessing, wantKnown: true},
		{raw: StatusInvalid, want: models.OrderStatusInvalid, wantKnown: true},
		{raw: StatusProcessed, want: models.OrderStatusProcessed, wantKnown: true},
		{raw: "UNKNOWN", want: "", wantKnown: false},
		{raw: "", want: "", wantKnown: false},
		{raw: "processed", want: "", wantKnown: false},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			status, known := mapStatus(tt.raw)
			assert.Equal(t, tt.want, status)
			assert.Equal(t, tt.wantKnown, known)
		})
	}
}

func TestSameAccrual(t *testing.T) {
	one := points.Points(100)
	alsoOne := points.Points(100)
	two := points.Points(200)

	tests := []struct {
		name string
		a    *points.Points
		b    *points.Points
		want bool
	}{
		{name: "both nil", a: nil, b: nil, want: true},
		{name: "left nil", a: nil, b: &one, want: false},
		{name: "right nil", a: &one, b: nil, want: false},
		{name: "same pointer", a: &one, b: &one, want: true},
		{name: "equal values", a: &one, b: &alsoOne, want: true},
		{name: "different values", a: &one, b: &two, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, sameAccrual(tt.a, tt.b))
		})
	}
}

func TestProcessBatchListPendingError(t *testing.T) {
	repo := &fakeOrderRepo{pendingErr: errors.New("boom")}
	worker := newTestWorker(t, repo, respondJSON(`{}`))

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	assert.Empty(t, updates)
	assert.Empty(t, marked)
}

func TestProcessBatchNoPendingOrders(t *testing.T) {
	repo := &fakeOrderRepo{}

	requests := 0
	worker := newTestWorker(t, repo, func(http.ResponseWriter, *http.Request) {
		requests++
	})

	assert.Zero(t, worker.processBatch(context.Background()))
	assert.Zero(t, requests)
	assert.Equal(t, 20, repo.gotLimit)
}

func TestProcessBatchUpdatesProcessedOrder(t *testing.T) {
	const number = "12345678903"

	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: number, Status: models.OrderStatusNew}},
	}
	worker := newTestWorker(t, repo, respondJSON(`{"order":"12345678903","status":"PROCESSED","accrual":729.98}`))

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	require.Len(t, updates, 1)
	assert.Equal(t, number, updates[0].number)
	assert.Equal(t, models.OrderStatusProcessed, updates[0].status)
	require.NotNil(t, updates[0].accrual)
	assert.Equal(t, points.Points(72998), *updates[0].accrual)
	assert.Empty(t, marked)
}

func TestProcessBatchDropsAccrualForNonProcessedStatus(t *testing.T) {
	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}},
	}
	worker := newTestWorker(t, repo, respondJSON(`{"order":"12345678903","status":"INVALID","accrual":100}`))

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, _, _ := repo.snapshot()
	require.Len(t, updates, 1)
	assert.Equal(t, models.OrderStatusInvalid, updates[0].status)
	assert.Nil(t, updates[0].accrual)
}

func TestProcessBatchMarksPolledWhenNothingChanged(t *testing.T) {
	const number = "12345678903"

	accrual := points.Points(10000)
	repo := &fakeOrderRepo{
		pending: []models.Order{{
			Number:  number,
			Status:  models.OrderStatusProcessed,
			Accrual: &accrual,
		}},
	}
	worker := newTestWorker(t, repo, respondJSON(`{"order":"12345678903","status":"PROCESSED","accrual":100}`))

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	assert.Empty(t, updates)
	assert.Equal(t, []string{number}, marked)
}

func TestProcessBatchMarksPolledOnlyCases(t *testing.T) {
	const number = "12345678903"

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "order not registered",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			},
		},
		{
			name:    "unknown accrual status",
			handler: respondJSON(`{"order":"12345678903","status":"WAT"}`),
		},
		{
			name: "accrual system failure",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
		{
			name:    "malformed accrual response",
			handler: respondJSON(`{"order":`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeOrderRepo{
				pending: []models.Order{{Number: number, Status: models.OrderStatusNew}},
			}
			worker := newTestWorker(t, repo, tt.handler)

			assert.Zero(t, worker.processBatch(context.Background()))

			updates, marked, _ := repo.snapshot()
			assert.Empty(t, updates)
			assert.Equal(t, []string{number}, marked)
		})
	}
}

func TestProcessBatchReturnsRetryAfterOnRateLimit(t *testing.T) {
	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}},
	}
	worker := newTestWorker(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	assert.Equal(t, 3*time.Second, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	assert.Empty(t, updates)
	assert.Empty(t, marked)
}

func TestProcessBatchSurvivesUpdateError(t *testing.T) {
	repo := &fakeOrderRepo{
		pending:   []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}},
		updateErr: errors.New("boom"),
	}
	worker := newTestWorker(t, repo, respondJSON(`{"order":"12345678903","status":"PROCESSED","accrual":1}`))

	assert.NotPanics(t, func() {
		assert.Zero(t, worker.processBatch(context.Background()))
	})

	updates, _, _ := repo.snapshot()
	assert.Len(t, updates, 1)
}

func TestProcessBatchSurvivesMarkPolledError(t *testing.T) {
	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}},
		markErr: errors.New("boom"),
	}
	worker := newTestWorker(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	assert.NotPanics(t, func() {
		assert.Zero(t, worker.processBatch(context.Background()))
	})

	_, marked, _ := repo.snapshot()
	assert.Len(t, marked, 1)
}

func TestProcessBatchHandlesSeveralOrdersConcurrently(t *testing.T) {
	numbers := []string{"12345678903", "79927398713", "4561261212345467"}

	pending := make([]models.Order, 0, len(numbers))
	for _, number := range numbers {
		pending = append(pending, models.Order{Number: number, Status: models.OrderStatusNew})
	}

	repo := &fakeOrderRepo{pending: pending}
	worker := newTestWorker(t, repo, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"x","status":"PROCESSED","accrual":10}`))
		_ = r
	})

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, _, _ := repo.snapshot()
	require.Len(t, updates, len(numbers))

	got := make([]string, 0, len(updates))
	for _, update := range updates {
		got = append(got, update.number)
		assert.Equal(t, models.OrderStatusProcessed, update.status)
	}
	assert.ElementsMatch(t, numbers, got)
}

func TestWorkerRunStopsOnContextCancel(t *testing.T) {
	polled := make(chan struct{})

	var once sync.Once
	repo := &fakeOrderRepo{
		onList: func(int) {
			once.Do(func() {
				close(polled)
			})
		},
	}
	worker := newTestWorker(t, repo, respondJSON(`{}`))

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-polled:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("worker did not poll pending orders")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after context cancellation")
	}

	_, _, listCalls := repo.snapshot()
	assert.Positive(t, listCalls)
}

func TestWorkerRunReturnsImmediatelyOnCanceledContext(t *testing.T) {
	repo := &fakeOrderRepo{}
	worker := newTestWorker(t, repo, respondJSON(`{}`))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop on canceled context")
	}

	_, _, listCalls := repo.snapshot()
	assert.Zero(t, listCalls)
}

func TestWorkerRunPausesAfterRateLimit(t *testing.T) {
	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: "12345678903", Status: models.OrderStatusNew}},
	}

	rateLimited := make(chan struct{})

	var once sync.Once
	worker := newTestWorker(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		once.Do(func() {
			close(rateLimited)
		})

		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()

	select {
	case <-rateLimited:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("worker did not reach the accrual system")
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop while waiting out the rate limit")
	}
}

func TestSleepReturnsFalseOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.False(t, sleep(ctx, time.Hour))
}

func TestSleepReturnsTrueAfterDelay(t *testing.T) {
	assert.True(t, sleep(context.Background(), time.Millisecond))
}

func TestProcessBatchRecoversFromTransientServerError(t *testing.T) {
	const number = "12345678903"

	var calls atomic.Int64

	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: number, Status: models.OrderStatusNew}},
	}
	worker := newConfiguredTestWorker(t, repo, func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":42}`))
	}, 3, WorkerConfig{
		PollInterval: 10 * time.Millisecond,
		BatchSize:    20,
		Concurrency:  4,
		OrderTimeout: 2 * time.Second,
	})

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	require.Len(t, updates, 1)
	assert.Equal(t, models.OrderStatusProcessed, updates[0].status)
	require.NotNil(t, updates[0].accrual)
	assert.Equal(t, points.Points(4200), *updates[0].accrual)
	assert.Empty(t, marked)
	assert.Equal(t, int64(2), calls.Load())
}

func TestProcessBatchMarksPolledWhenOrderTimesOut(t *testing.T) {
	const number = "12345678903"

	repo := &fakeOrderRepo{
		pending: []models.Order{{Number: number, Status: models.OrderStatusNew}},
	}
	worker := newConfiguredTestWorker(t, repo, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}

		w.WriteHeader(http.StatusOK)
	}, 0, WorkerConfig{
		PollInterval: 10 * time.Millisecond,
		BatchSize:    20,
		Concurrency:  4,
		OrderTimeout: 50 * time.Millisecond,
	})

	ctx := context.Background()

	start := time.Now()
	assert.Zero(t, worker.processBatch(ctx))
	assert.Less(t, time.Since(start), time.Second)

	assert.NoError(t, ctx.Err())

	updates, marked, _ := repo.snapshot()
	assert.Empty(t, updates)
	assert.Equal(t, []string{number}, marked)
}

func TestProcessBatchKeepsGoingWhenOneOrderTimesOut(t *testing.T) {
	const slowNumber = "12345678903"
	const fastNumber = "79927398713"

	repo := &fakeOrderRepo{
		pending: []models.Order{
			{Number: slowNumber, Status: models.OrderStatusNew},
			{Number: fastNumber, Status: models.OrderStatusNew},
		},
	}
	worker := newConfiguredTestWorker(t, repo, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, slowNumber) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"79927398713","status":"PROCESSED","accrual":7}`))
	}, 0, WorkerConfig{
		PollInterval: 10 * time.Millisecond,
		BatchSize:    20,
		Concurrency:  4,
		OrderTimeout: 50 * time.Millisecond,
	})

	assert.Zero(t, worker.processBatch(context.Background()))

	updates, marked, _ := repo.snapshot()
	require.Len(t, updates, 1)
	assert.Equal(t, fastNumber, updates[0].number)
	assert.Equal(t, models.OrderStatusProcessed, updates[0].status)
	assert.Equal(t, []string{slowNumber}, marked)
}

func TestNewWorkerAppliesDefaultOrderTimeout(t *testing.T) {
	worker := NewWorker(nil, nil, WorkerConfig{})
	assert.Equal(t, defaultOrderTimeout, worker.cfg.OrderTimeout)

	worker = NewWorker(nil, nil, WorkerConfig{OrderTimeout: -time.Second})
	assert.Equal(t, defaultOrderTimeout, worker.cfg.OrderTimeout)

	worker = NewWorker(nil, nil, WorkerConfig{OrderTimeout: time.Minute})
	assert.Equal(t, time.Minute, worker.cfg.OrderTimeout)
}
