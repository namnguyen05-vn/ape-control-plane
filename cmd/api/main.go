// Command api runs the APE control-plane HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"ape-control-plane/internal/bootstrap"
	"ape-control-plane/internal/infrastructure/config"
	"ape-control-plane/internal/infrastructure/logger"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := config.Load()
	if err != nil {
		logger.New(os.Stderr, config.Log{Format: "text"}, "api").Error("configuration", "error", err)
		return 2
	}
	log := logger.New(os.Stdout, cfg.Log, "api")
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := bootstrap.RunAPI(ctx, cfg, log); err != nil {
		log.Error("api stopped with error", "error", err)
		return 1
	}
	return 0
}
