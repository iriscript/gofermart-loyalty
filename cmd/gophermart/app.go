package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/iriscript/gofermart-loyalty/internal/configs"
	"github.com/iriscript/gofermart-loyalty/internal/server"
)

// Run builds the service from configuration and blocks until it is asked to shut down.
func Run() error {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	cfg, err := configs.NewConfiguration()
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}
	srv, err := server.New(cfg)
	if err != nil {
		return fmt.Errorf("create server error: %w", err)
	}

	startErr := srv.Start()

	var stopReason string
	select {
	case err = <-startErr:
		stopReason = fmt.Sprintf("start server error: %v", err)
	case qs := <-quit:
		stopReason = fmt.Sprintf("received signal %s", qs.String())
	}

	log.Printf("%s\nshutting down server...\n", stopReason)
	if err := srv.Stop(); err != nil {
		log.Printf("stop server error: %v\n", err)
		return err
	}
	log.Println("server stopped")
	return nil
}
