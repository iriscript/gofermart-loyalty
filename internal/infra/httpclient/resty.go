// Package httpclient builds HTTP clients for external systems.
package httpclient

import (
	"time"

	"github.com/go-resty/resty/v2"
)

// NewScoringSystem returns an HTTP client addressed at the accrual system, bounding every single attempt by timeout.
func NewScoringSystem(address string, debug bool, timeout time.Duration) *resty.Client {
	client := resty.New()
	client.SetDebug(debug)
	client.SetBaseURL(address)
	client.SetTimeout(timeout)

	return client
}
