// Package httpclient builds HTTP clients for external systems.
package httpclient

import (
	"github.com/go-resty/resty/v2"
)

// NewScoringSystem returns an HTTP client addressed at the accrual system.
func NewScoringSystem(address string, debug bool) *resty.Client {
	client := resty.New()
	client.SetDebug(debug)
	client.SetBaseURL(address)

	return client
}
