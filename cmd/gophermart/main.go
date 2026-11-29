// Package main starts the Gophermart loyalty service.
package main

import "github.com/rs/zerolog/log"

func main() {
	if err := Run(); err != nil {
		log.Fatal().Err(err).Msg("service stopped with error")
	}
}
