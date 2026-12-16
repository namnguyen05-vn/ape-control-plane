package provider

import (
	"net/http"

	"ape-control-plane/internal/interfaces/http/httpx"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	var req deleteProviderRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.uc.Delete(r.Context(), middleware.Principal(r), id, req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
