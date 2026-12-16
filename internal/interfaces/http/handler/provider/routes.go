package provider

import "github.com/go-chi/chi/v5"

// Register mounts the Provider endpoints onto r (under /api/v1).
func (h *Handler) Register(r chi.Router) {
	r.Route("/providers", func(r chi.Router) {
		r.Get("/", h.list)
		r.Post("/", h.create)
		r.Route("/{providerId}", func(r chi.Router) {
			r.Get("/", h.get)
			r.Put("/", h.update)
			r.Delete("/", h.delete)
			r.Post("/lock", h.lock)
			r.Post("/unlock", h.unlock)
			r.Post("/resend-invitation", h.resendInvitation)
		})
	})
}
