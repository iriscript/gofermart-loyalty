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
)

const (
	StatusRegistered = "REGISTERED"
	StatusProcessing = "PROCESSING"
	StatusInvalid    = "INVALID"
	StatusProcessed  = "PROCESSED"
)

const defaultRetryAfter = time.Second

var ErrOrderNotRegistered = errors.New("order is not registered in the accrual system")

type TooManyRequestsError struct {
	RetryAfter time.Duration
}

func (e *TooManyRequestsError) Error() string {
	return fmt.Sprintf("accrual system rate limit exceeded, retry after %s", e.RetryAfter)
}

type OrderInfo struct {
	Order   string   `json:"order"`
	Status  string   `json:"status"`
	Accrual *float64 `json:"accrual"`
}

type Client struct {
	rest *resty.Client
}

func NewClient(rest *resty.Client) *Client {
	return &Client{
		rest: rest,
	}
}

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

	return defaultRetryAfter
}
