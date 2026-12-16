package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"ape-control-plane/internal/infrastructure/config"
	httpdelivery "ape-control-plane/internal/interfaces/http"
	providerhandler "ape-control-plane/internal/interfaces/http/handler/provider"
	"ape-control-plane/internal/interfaces/http/handler/system"
	tenanthandler "ape-control-plane/internal/interfaces/http/handler/tenant"
	userhandler "ape-control-plane/internal/interfaces/http/handler/user"
)

// NewAPIHandler builds the complete HTTP handler from a container.
func NewAPIHandler(c *Container) http.Handler {
	s := c.Services
	return httpdelivery.NewRouter(
		httpdelivery.RouterConfig{
			AllowedOrigins: c.Config.HTTP.AllowedOrigins,
			Tokens:         c.Tokens,
			Log:            c.Log,
		},
		httpdelivery.Handlers{
			System: system.New(
				system.Check{Name: "database", Probe: c.PingDatabase},
				system.Check{Name: "cache", Probe: c.PingCache},
			),
			User:     userhandler.New(s.User),
			Provider: providerhandler.New(s.Provider),
			Tenant:   tenanthandler.New(s.Tenant),
		},
	)
}

// RunAPI runs the HTTP API until ctx is cancelled, then shuts down gracefully.
func RunAPI(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	c, err := NewContainer(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer func() {
		if err := c.Close(); err != nil {
			log.Error("closing resources", "error", err)
		}
	}()

	listener, err := net.Listen("tcp", cfg.HTTP.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTP.Addr, err)
	}
	server := httpdelivery.NewServer(cfg.HTTP.Addr, NewAPIHandler(c))

	serveErr := make(chan error, 1)
	go func() {
		log.Info("http server listening", "addr", listener.Addr().String(), "env", cfg.Env)
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down http server")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
