// Package e2e exercises the HTTP API end to end with real wiring (bootstrap).
// It needs PostgreSQL: set TEST_DATABASE_URL, otherwise it is skipped.
package e2e

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ape-control-plane/internal/bootstrap"
	"ape-control-plane/internal/infrastructure/config"
)

func TestOperationalEndpoints(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	cfg := config.Config{
		Env:      config.EnvDevelopment,
		Database: config.Database{URL: url, MaxConns: 1, AutoMigrate: true},
		Auth:     config.Auth{JWTSecret: strings.Repeat("s", 32), JWTIssuer: "test", TokenTTL: time.Hour},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	c, err := bootstrap.NewContainer(context.Background(), cfg, log)
	if err != nil {
		t.Fatalf("container: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	api := bootstrap.NewAPIHandler(c)

	for _, path := range []string{"/healthz", "/readyz", "/openapi.yaml", "/scalar"} {
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s: got status %d", path, rec.Code)
		}
	}
}
