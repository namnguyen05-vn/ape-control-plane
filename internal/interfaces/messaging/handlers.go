// Package messaging is the event-driven delivery layer: it decodes Kafka messages
// and invokes application use cases, like HTTP handlers do for requests.
package messaging

import "ape-control-plane/internal/infrastructure/messaging/kafka"

// Handlers maps each consumed topic to its handler. Register new topics here.
func Handlers() map[string]kafka.Handler {
	return map[string]kafka.Handler{}
}
