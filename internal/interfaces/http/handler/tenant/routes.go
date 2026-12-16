package tenant

import "github.com/go-chi/chi/v5"

// Register mounts the Permission Plan and Tenant endpoints onto r (under /api/v1).
func (h *Handler) Register(r chi.Router) {
	r.Get("/permission-plans", h.listPlans)
	r.Route("/providers/{providerId}/tenants", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{tenantId}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Put("/", h.update)
			r.Delete("/", h.delete)
			r.Post("/lock", h.lock)
			r.Post("/unlock", h.unlock)
			r.Post("/resend-invitation", h.resendInvitation)
		})
	})
}
