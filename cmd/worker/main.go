// Command worker runs the APE control-plane Kafka consumer.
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
		logger.New(os.Stderr, config.Log{Format: "text"}, "worker").Error("configuration", "error", err)
		return 2
	}
	log := logger.New(os.Stdout, cfg.Log, "worker")
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := bootstrap.RunWorker(ctx, cfg, log); err != nil {
		log.Error("worker stopped with error", "error", err)
		return 1
	}
	return 0
}
