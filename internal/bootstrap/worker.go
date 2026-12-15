package bootstrap

import (
	"context"
	"errors"
	"log/slog"

	"ape-control-plane/internal/infrastructure/config"
	"ape-control-plane/internal/infrastructure/messaging/kafka"
	"ape-control-plane/internal/interfaces/messaging"
)

// RunWorker consumes Kafka topics until ctx is cancelled.
func RunWorker(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	if len(cfg.Kafka.Brokers) == 0 {
		return errors.New("worker requires KAFKA_BROKERS")
	}
	c, err := NewContainer(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer func() {
		if err := c.Close(); err != nil {
			log.Error("closing resources", "error", err)
		}
	}()

	consumer := kafka.NewConsumer(cfg.Kafka.Brokers, cfg.Kafka.GroupID, messaging.Handlers(), log)
	log.Info("worker consuming", "brokers", cfg.Kafka.Brokers, "group", cfg.Kafka.GroupID)
	consumer.Run(ctx)
	<-ctx.Done() // keep running while no topic is registered
	log.Info("worker stopped")
	return nil
}
