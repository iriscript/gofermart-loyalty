package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	return newRetryingClient(t, 0, handler)
}

func newRetryingClient(t *testing.T, retryCount int, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(resty.New().SetBaseURL(server.URL), retryCount)
}

func countingHandler(calls *atomic.Int64, handler func(w http.ResponseWriter, r *http.Request, call int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		handler(w, r, calls.Add(1))
	}
}

func TestClientGetOrderProcessed(t *testing.T) {
	const number = "12345678903"

	var gotPath string

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":500.5}`))
	})

	info, err := client.GetOrder(context.Background(), number)
	require.NoError(t, err)

	assert.Equal(t, "/api/orders/"+number, gotPath)
	assert.Equal(t, number, info.Order)
	assert.Equal(t, StatusProcessed, info.Status)
	require.NotNil(t, info.Accrual)
	assert.Equal(t, points.Points(50050), *info.Accrual)
}

func TestClientGetOrderWithoutAccrual(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSING","accrual":null}`))
	})

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.NoError(t, err)

	assert.Equal(t, StatusProcessing, info.Status)
	assert.Nil(t, info.Accrual)
}

func TestClientGetOrderNotRegistered(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.ErrorIs(t, err, ErrOrderNotRegistered)
	assert.Equal(t, OrderInfo{}, info)
}

func TestClientGetOrderTooManyRequests(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	_, err := client.GetOrder(context.Background(), "12345678903")
	require.Error(t, err)

	var rateLimit *TooManyRequestsError
	require.ErrorAs(t, err, &rateLimit)
	assert.Equal(t, 5*time.Second, rateLimit.RetryAfter)
	assert.Contains(t, rateLimit.Error(), "5s")
}

func TestClientGetOrderTooManyRequestsWithoutHeader(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})

	_, err := client.GetOrder(context.Background(), "12345678903")

	var rateLimit *TooManyRequestsError
	require.ErrorAs(t, err, &rateLimit)
	assert.Equal(t, defaultRetryAfter, rateLimit.RetryAfter)
}

func TestClientGetOrderUnexpectedStatus(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusBadGateway} {
		client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		})

		info, err := client.GetOrder(context.Background(), "12345678903")
		require.Error(t, err)
		assert.ErrorContains(t, err, "accrual system returned")
		assert.NotErrorIs(t, err, ErrOrderNotRegistered)
		assert.Equal(t, OrderInfo{}, info)
	}
}

func TestClientGetOrderMalformedJSON(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":`))
	})

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.ErrorContains(t, err, "decode accrual response")
	assert.Equal(t, OrderInfo{}, info)
}

func TestClientGetOrderCanceledContext(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	info, err := client.GetOrder(ctx, "12345678903")
	require.ErrorContains(t, err, "request accrual system")
	assert.True(t, errors.Is(err, context.Canceled))
	assert.Equal(t, OrderInfo{}, info)
}

func TestRetryAfter(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   time.Duration
	}{
		{name: "empty", header: "", want: defaultRetryAfter},
		{name: "seconds", header: "7", want: 7 * time.Second},
		{name: "zero seconds", header: "0", want: defaultRetryAfter},
		{name: "negative seconds", header: "-3", want: defaultRetryAfter},
		{name: "garbage", header: "soon", want: defaultRetryAfter},
		{name: "date in the past", header: "Mon, 02 Jan 2006 15:04:05 GMT", want: defaultRetryAfter},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, retryAfter(tt.header))
		})
	}
}

func TestRetryAfterFutureDate(t *testing.T) {
	header := time.Now().Add(time.Minute).UTC().Format(http.TimeFormat)

	got := retryAfter(header)
	assert.Positive(t, got)
	assert.LessOrEqual(t, got, time.Minute)
	assert.Greater(t, got, 30*time.Second)
}

func TestClientGetOrderRetriesServerErrors(t *testing.T) {
	var calls atomic.Int64

	client := newRetryingClient(t, 3, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, call int64) {
		if call < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":10}`))
	}))

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.NoError(t, err)

	assert.Equal(t, StatusProcessed, info.Status)
	assert.Equal(t, int64(3), calls.Load())
}

func TestClientGetOrderGivesUpAfterRetries(t *testing.T) {
	const retryCount = 3

	var calls atomic.Int64

	client := newRetryingClient(t, retryCount, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, _ int64) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.ErrorContains(t, err, "accrual system returned 500")

	assert.Equal(t, OrderInfo{}, info)
	assert.Equal(t, int64(retryCount+1), calls.Load())
}

func TestClientGetOrderDoesNotRetryRateLimit(t *testing.T) {
	var calls atomic.Int64

	client := newRetryingClient(t, 3, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, _ int64) {
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusTooManyRequests)
	}))

	_, err := client.GetOrder(context.Background(), "12345678903")

	var rateLimit *TooManyRequestsError
	require.ErrorAs(t, err, &rateLimit)

	assert.Equal(t, 3*time.Second, rateLimit.RetryAfter)
	assert.Equal(t, int64(1), calls.Load())
}

func TestClientGetOrderDoesNotRetryNotRegistered(t *testing.T) {
	var calls atomic.Int64

	client := newRetryingClient(t, 3, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, _ int64) {
		w.WriteHeader(http.StatusNoContent)
	}))

	_, err := client.GetOrder(context.Background(), "12345678903")
	require.ErrorIs(t, err, ErrOrderNotRegistered)

	assert.Equal(t, int64(1), calls.Load())
}

func TestClientGetOrderRetriesTransportError(t *testing.T) {
	var calls atomic.Int64

	client := newRetryingClient(t, 3, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, call int64) {
		if call == 1 {
			panic(http.ErrAbortHandler)
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"order":"12345678903","status":"PROCESSED","accrual":10}`))
	}))

	info, err := client.GetOrder(context.Background(), "12345678903")
	require.NoError(t, err)

	assert.Equal(t, StatusProcessed, info.Status)
	assert.GreaterOrEqual(t, calls.Load(), int64(2))
}

func TestClientGetOrderStopsRetryingWhenContextExpires(t *testing.T) {
	const retryCount = 10

	var calls atomic.Int64

	client := newRetryingClient(t, retryCount, countingHandler(&calls, func(w http.ResponseWriter, _ *http.Request, _ int64) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusInternalServerError)
	}))

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()

	_, err := client.GetOrder(ctx, "12345678903")
	require.Error(t, err)

	assert.Positive(t, calls.Load())
	assert.Less(t, calls.Load(), int64(retryCount+1))
}

func TestShouldRetry(t *testing.T) {
	tests := []struct {
		name   string
		status int
		err    error
		want   bool
	}{
		{name: "transport error", err: errors.New("connection refused"), want: true},
		{name: "internal server error", status: http.StatusInternalServerError, want: true},
		{name: "bad gateway", status: http.StatusBadGateway, want: true},
		{name: "service unavailable", status: http.StatusServiceUnavailable, want: true},
		{name: "ok", status: http.StatusOK, want: false},
		{name: "no content", status: http.StatusNoContent, want: false},
		{name: "too many requests", status: http.StatusTooManyRequests, want: false},
		{name: "not found", status: http.StatusNotFound, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &resty.Response{RawResponse: &http.Response{StatusCode: tt.status}}
			assert.Equal(t, tt.want, shouldRetry(resp, tt.err))
		})
	}
}
