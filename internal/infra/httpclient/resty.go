package httpclient

import (
	"github.com/go-resty/resty/v2"
)

func NewScoringSystem(address string, debug bool) *resty.Client {
	client := resty.New()
	client.SetDebug(debug)
	client.SetBaseURL(address)

	return client
}
