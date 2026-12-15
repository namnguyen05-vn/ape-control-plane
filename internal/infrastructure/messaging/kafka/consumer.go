package kafka

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	kafkago "github.com/segmentio/kafka-go"
)

const retryDelay = time.Second

// Handler processes one message. Returning an error logs it; the offset is still
// committed so a malformed message cannot block the partition.
type Handler func(ctx context.Context, payload []byte) error

// Consumer runs one consumer-group reader per topic and dispatches to handlers.
type Consumer struct {
	readers  map[string]*kafkago.Reader
	handlers map[string]Handler
	log      *slog.Logger
}

// NewConsumer subscribes the consumer group to every topic in handlers.
func NewConsumer(brokers []string, groupID string, handlers map[string]Handler, log *slog.Logger) *Consumer {
	readers := make(map[string]*kafkago.Reader, len(handlers))
	for topic := range handlers {
		readers[topic] = kafkago.NewReader(kafkago.ReaderConfig{
			Brokers: brokers,
			GroupID: groupID,
			Topic:   topic,
		})
	}
	return &Consumer{readers: readers, handlers: handlers, log: log}
}

// Run consumes until ctx is cancelled, then closes the readers.
func (c *Consumer) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for topic, reader := range c.readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.consume(ctx, topic, reader)
		}()
	}
	wg.Wait()
	for _, r := range c.readers {
		_ = r.Close()
	}
}

func (c *Consumer) consume(ctx context.Context, topic string, reader *kafkago.Reader) {
	handler := c.handlers[topic]
	for {
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return
			}
			c.log.ErrorContext(ctx, "kafka fetch failed", "topic", topic, "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(retryDelay):
			}
			continue
		}
		if err := handler(ctx, msg.Value); err != nil {
			c.log.ErrorContext(ctx, "kafka message handling failed",
				"topic", topic, "partition", msg.Partition, "offset", msg.Offset, "error", err)
		}
		if err := reader.CommitMessages(ctx, msg); err != nil && ctx.Err() == nil {
			c.log.ErrorContext(ctx, "kafka commit failed", "topic", topic, "error", err)
		}
	}
}
