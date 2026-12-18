// Package provider exposes the Provider HTTP endpoints.
package provider

import (
	"context"
	"net/http"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/identity"
	domainprovider "ape-control-plane/internal/domain/provider"
	"ape-control-plane/internal/interfaces/http/httpx"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
)

// UseCases defines the application/provider operations required by the HTTP handler.
type UseCases interface {
	List(ctx context.Context, p identity.Principal, filter domainprovider.ListFilter, page port.PageRequest) (port.Page[domainprovider.Provider], error)
	Get(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error)
	Create(ctx context.Context, p identity.Principal, in domainprovider.CreateInput) (domainprovider.Provider, error)
	Update(ctx context.Context, p identity.Principal, id string, in domainprovider.UpdateInput) (domainprovider.Provider, error)
	Lock(ctx context.Context, p identity.Principal, id, confirmName string) (domainprovider.Provider, error)
	Unlock(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error)
	Delete(ctx context.Context, p identity.Principal, id, password string) error
	ResendOwnerInvitation(ctx context.Context, p identity.Principal, id string) error
}

// Handler serves the Provider HTTP endpoints.
type Handler struct {
	uc UseCases
}

// New creates a Provider Handler.
func New(uc UseCases) *Handler {
	return &Handler{uc: uc}
}

// list handles GET /api/v1/providers.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.Page(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	filter, err := parseListFilter(r)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.List(r.Context(), middleware.Principal(r), filter, page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, result, toProviderResponse)
}

// get handles GET /api/v1/providers/{providerId}.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	result, err := h.uc.Get(r.Context(), middleware.Principal(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toProviderResponse(result))
}

// create handles POST /api/v1/providers.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req createProviderRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Create(r.Context(), middleware.Principal(r), req.toDomain())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, toProviderResponse(result))
}

// update handles PUT /api/v1/providers/{providerId}.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	var req updateProviderRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Update(r.Context(), middleware.Principal(r), id, req.toDomain())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toProviderResponse(result))
}

// delete handles DELETE /api/v1/providers/{providerId}.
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

// lock handles POST /api/v1/providers/{providerId}/lock.
func (h *Handler) lock(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	var req lockProviderRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Lock(r.Context(), middleware.Principal(r), id, req.ConfirmName)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toProviderResponse(result))
}

// unlock handles POST /api/v1/providers/{providerId}/unlock.
func (h *Handler) unlock(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	var req struct{}
	if err := httpx.Decode(w, r, &req, true); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Unlock(r.Context(), middleware.Principal(r), id)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toProviderResponse(result))
}

// resendInvitation handles POST /api/v1/providers/{providerId}/resend-invitation.
func (h *Handler) resendInvitation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "providerId")
	if err := h.uc.ResendOwnerInvitation(r.Context(), middleware.Principal(r), id); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
