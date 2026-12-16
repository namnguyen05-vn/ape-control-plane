// Package http assembles the HTTP delivery layer: middleware chain, route
// mounting and the server. Feature endpoints live in handler/<feature>.
package http

import (
	"log/slog"
	"net/http"

	"ape-control-plane/internal/interfaces/http/handler/provider"
	"ape-control-plane/internal/interfaces/http/handler/system"
	"ape-control-plane/internal/interfaces/http/handler/tenant"
	"ape-control-plane/internal/interfaces/http/handler/user"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

// Handlers groups every feature handler mounted by the router.
type Handlers struct {
	System   *system.Handler
	User     *user.Handler
	Provider *provider.Handler
	Tenant   *tenant.Handler
}

// RouterConfig configures cross-cutting HTTP behaviour.
type RouterConfig struct {
	AllowedOrigins []string
	Tokens         middleware.TokenVerifier
	Log            *slog.Logger
}

// NewRouter builds the full route table.
//
//	/healthz /readyz /openapi.yaml /scalar    operational, public
//	/api/v1/...                               bearer token required
func NewRouter(cfg RouterConfig, h Handlers) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(middleware.Recover(cfg.Log))
	r.Use(middleware.AccessLog(cfg.Log))
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.CORS(cfg.AllowedOrigins))

	h.System.Register(r)

	r.Route("/api/v1", func(api chi.Router) {
		api.Use(middleware.RequireAuth(cfg.Tokens))
		h.User.Register(api)
		if h.Provider != nil {
			h.Provider.Register(api)
		}
		if h.Tenant != nil {
			h.Tenant.Register(api)
		}
	})
	return r
}
