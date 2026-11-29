package accrual

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return NewClient(resty.New().SetBaseURL(server.URL))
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
	assert.InDelta(t, 500.5, *info.Accrual, 1e-9)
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
