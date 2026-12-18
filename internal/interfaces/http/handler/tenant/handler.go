// Package tenant exposes the Tenant and Permission Plan HTTP endpoints.
package tenant

import (
	"context"
	"net/http"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/identity"
	domaintenant "ape-control-plane/internal/domain/tenant"
	"ape-control-plane/internal/interfaces/http/httpx"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
)

// UseCases defines the application/tenant operations required by the HTTP handler.
type UseCases interface {
	ListPlans(ctx context.Context, p identity.Principal) ([]domaintenant.PermissionPlan, error)
	List(ctx context.Context, p identity.Principal, providerID string, filter domaintenant.ListFilter, page port.PageRequest) (port.Page[domaintenant.Tenant], error)
	Get(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error)
	Create(ctx context.Context, p identity.Principal, providerID string, in domaintenant.CreateInput) (domaintenant.Tenant, error)
	Update(ctx context.Context, p identity.Principal, providerID, tenantID string, in domaintenant.UpdateInput) (domaintenant.Tenant, error)
	Lock(ctx context.Context, p identity.Principal, providerID, tenantID, confirmName string) (domaintenant.Tenant, error)
	Unlock(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error)
	Delete(ctx context.Context, p identity.Principal, providerID, tenantID, password string) error
	ResendOwnerInvitation(ctx context.Context, p identity.Principal, providerID, tenantID string) error
}

// Handler serves the Tenant and Permission Plan HTTP endpoints.
type Handler struct {
	uc UseCases
}

// New creates a Tenant Handler.
func New(uc UseCases) *Handler {
	return &Handler{uc: uc}
}

// listPlans handles GET /api/v1/permission-plans.
func (h *Handler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.uc.ListPlans(r.Context(), middleware.Principal(r))
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	items := make([]permissionPlanResponse, 0, len(plans))
	for _, p := range plans {
		items = append(items, toPermissionPlanResponse(p))
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// list handles GET /api/v1/providers/{providerId}/tenants.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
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
	result, err := h.uc.List(r.Context(), middleware.Principal(r), providerID, filter, page)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.List(w, result, toTenantResponse)
}

// get handles GET /api/v1/providers/{providerId}/tenants/{tenantId}.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	result, err := h.uc.Get(r.Context(), middleware.Principal(r), providerID, tenantID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toTenantResponse(result))
}

// create handles POST /api/v1/providers/{providerId}/tenants.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	var req createTenantRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Create(r.Context(), middleware.Principal(r), providerID, req.toDomain())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, toTenantResponse(result))
}

// update handles PUT /api/v1/providers/{providerId}/tenants/{tenantId}.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	var req updateTenantRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Update(r.Context(), middleware.Principal(r), providerID, tenantID, req.toDomain())
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toTenantResponse(result))
}

// delete handles DELETE /api/v1/providers/{providerId}/tenants/{tenantId}.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	var req deleteTenantRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	if err := h.uc.Delete(r.Context(), middleware.Principal(r), providerID, tenantID, req.Password); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// lock handles POST /api/v1/providers/{providerId}/tenants/{tenantId}/lock.
func (h *Handler) lock(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	var req lockTenantRequest
	if err := httpx.Decode(w, r, &req, false); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Lock(r.Context(), middleware.Principal(r), providerID, tenantID, req.ConfirmName)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toTenantResponse(result))
}

// unlock handles POST /api/v1/providers/{providerId}/tenants/{tenantId}/unlock.
func (h *Handler) unlock(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	var req struct{}
	if err := httpx.Decode(w, r, &req, true); err != nil {
		httpx.Error(w, r, err)
		return
	}
	result, err := h.uc.Unlock(r.Context(), middleware.Principal(r), providerID, tenantID)
	if err != nil {
		httpx.Error(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toTenantResponse(result))
}

// resendInvitation handles POST /api/v1/providers/{providerId}/tenants/{tenantId}/resend-invitation.
func (h *Handler) resendInvitation(w http.ResponseWriter, r *http.Request) {
	providerID := chi.URLParam(r, "providerId")
	tenantID := chi.URLParam(r, "tenantId")
	if err := h.uc.ResendOwnerInvitation(r.Context(), middleware.Principal(r), providerID, tenantID); err != nil {
		httpx.Error(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
