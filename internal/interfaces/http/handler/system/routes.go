package system

import "github.com/go-chi/chi/v5"

// Register mounts the operational endpoints (no authentication).
func (h *Handler) Register(r chi.Router) {
	r.Get("/healthz", h.healthz)
	r.Get("/readyz", h.readyz)
	r.Get("/openapi.yaml", h.openAPISpec)
	r.Get("/scalar", h.docs)
}
