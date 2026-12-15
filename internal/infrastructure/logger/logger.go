// Package logger builds the process-wide structured logger (log/slog).
package logger

import (
	"io"
	"log/slog"
	"strings"

	"ape-control-plane/internal/infrastructure/config"
)

// New returns a JSON or text slog.Logger at the configured level.
func New(w io.Writer, cfg config.Log, service string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(cfg.Level)}
	var h slog.Handler
	if strings.EqualFold(cfg.Format, "json") {
		h = slog.NewJSONHandler(w, opts)
	} else {
		h = slog.NewTextHandler(w, opts)
	}
	return slog.New(h).With("service", service)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
