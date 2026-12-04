// Package accrual polls the external accrual system and applies its results to orders.
package accrual

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/iriscript/gofermart-loyalty/internal/points"
	"github.com/rs/zerolog/log"
)

const (
	// StatusRegistered means the accrual system accepted the order but has not started calculating.
	StatusRegistered = "REGISTERED"
	// StatusProcessing means the accrual system is calculating the reward.
	StatusProcessing = "PROCESSING"
	// StatusInvalid means the accrual system rejected the order number.
	StatusInvalid = "INVALID"
	// StatusProcessed means the reward is calculated and final.
	StatusProcessed = "PROCESSED"
)

const defaultRetryAfter = time.Second

const (
	retryWaitTime    = 200 * time.Millisecond
	retryMaxWaitTime = 2 * time.Second
)

// ErrOrderNotRegistered means the accrual system does not know the order number.
var ErrOrderNotRegistered = errors.New("order is not registered in the accrual system")

// TooManyRequestsError reports that the accrual system rate limit was hit and polling must pause.
type TooManyRequestsError struct {
	RetryAfter time.Duration
}

// Error implements the error interface.
func (e *TooManyRequestsError) Error() string {
	return fmt.Sprintf("accrual system rate limit exceeded, retry after %s", e.RetryAfter)
}

// OrderInfo is the accrual system's view of a single order.
type OrderInfo struct {
	Order   string         `json:"order"`
	Status  string         `json:"status"`
	Accrual *points.Points `json:"accrual"`
}

// Client talks to the external accrual system over HTTP.
type Client struct {
	rest *resty.Client
}

// NewClient returns a Client issuing requests through rest, repeating a failed request up to retryCount times. A non-positive retryCount disables retries.
func NewClient(rest *resty.Client, retryCount int) *Client {
	if retryCount > 0 {
		rest.SetRetryCount(retryCount).
			SetRetryWaitTime(retryWaitTime).
			SetRetryMaxWaitTime(retryMaxWaitTime).
			AddRetryCondition(shouldRetry)
	}

	return &Client{
		rest: rest,
	}
}

func shouldRetry(resp *resty.Response, err error) bool {
	if err != nil {
		return true
	}

	return resp.StatusCode() >= http.StatusInternalServerError
}

// GetOrder returns the accrual system's status for number.
func (c *Client) GetOrder(ctx context.Context, number string) (OrderInfo, error) {
	resp, err := c.rest.R().
		SetContext(ctx).
		SetPathParam("number", number).
		Get("/api/orders/{number}")
	if err != nil {
		return OrderInfo{}, fmt.Errorf("request accrual system: %w", err)
	}

	switch resp.StatusCode() {
	case http.StatusOK:
		var info OrderInfo
		if err := json.Unmarshal(resp.Body(), &info); err != nil {
			return OrderInfo{}, fmt.Errorf("decode accrual response: %w", err)
		}
		return info, nil
	case http.StatusNoContent:
		return OrderInfo{}, ErrOrderNotRegistered
	case http.StatusTooManyRequests:
		return OrderInfo{}, &TooManyRequestsError{
			RetryAfter: retryAfter(resp.Header().Get("Retry-After")),
		}
	default:
		return OrderInfo{}, fmt.Errorf("accrual system returned %d", resp.StatusCode())
	}
}

func retryAfter(header string) time.Duration {
	if header == "" {
		return defaultRetryAfter
	}

	if seconds, err := strconv.Atoi(header); err == nil {
		if seconds <= 0 {
			return defaultRetryAfter
		}
		return time.Duration(seconds) * time.Second
	}

	if date, err := http.ParseTime(header); err == nil {
		if delay := time.Until(date); delay > 0 {
			return delay
		}
		return defaultRetryAfter
	}

	log.Warn().
		Str("header", header).
		Dur("fallback", defaultRetryAfter).
		Msg("unexpected Retry-After format from accrual system")

	return defaultRetryAfter
}
