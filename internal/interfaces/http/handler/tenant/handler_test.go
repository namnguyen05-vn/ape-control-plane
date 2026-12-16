package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/identity"
	domaintenant "ape-control-plane/internal/domain/tenant"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
)

type stubUseCases struct {
	plans      []domaintenant.PermissionPlan
	listPage   port.Page[domaintenant.Tenant]
	tenant     domaintenant.Tenant
	err        error
	lastFilter domaintenant.ListFilter
	lastPage   port.PageRequest
	lastCreate domaintenant.CreateInput
	lastUpdate domaintenant.UpdateInput
	lastLock   string
}

func (s *stubUseCases) ListPlans(context.Context, identity.Principal) ([]domaintenant.PermissionPlan, error) {
	return s.plans, s.err
}

func (s *stubUseCases) List(_ context.Context, _ identity.Principal, _ string, filter domaintenant.ListFilter, page port.PageRequest) (port.Page[domaintenant.Tenant], error) {
	s.lastFilter = filter
	s.lastPage = page
	return s.listPage, s.err
}

func (s *stubUseCases) Get(context.Context, identity.Principal, string, string) (domaintenant.Tenant, error) {
	return s.tenant, s.err
}

func (s *stubUseCases) Create(_ context.Context, _ identity.Principal, _ string, in domaintenant.CreateInput) (domaintenant.Tenant, error) {
	s.lastCreate = in
	return s.tenant, s.err
}

func (s *stubUseCases) Update(_ context.Context, _ identity.Principal, _, _ string, in domaintenant.UpdateInput) (domaintenant.Tenant, error) {
	s.lastUpdate = in
	return s.tenant, s.err
}

func (s *stubUseCases) Lock(_ context.Context, _ identity.Principal, _, _, confirmName string) (domaintenant.Tenant, error) {
	s.lastLock = confirmName
	return s.tenant, s.err
}

func (s *stubUseCases) Unlock(context.Context, identity.Principal, string, string) (domaintenant.Tenant, error) {
	return s.tenant, s.err
}

func (s *stubUseCases) Delete(context.Context, identity.Principal, string, string, string) error {
	return s.err
}

func (s *stubUseCases) ResendOwnerInvitation(context.Context, identity.Principal, string, string) error {
	return s.err
}

type stubVerifier struct{}

func (stubVerifier) Verify(raw string) (identity.Principal, error) {
	if raw != "valid-token" {
		return identity.Principal{}, identity.ErrInvalidToken
	}
	return identity.Principal{
		UserID:     "u-1",
		ProviderID: "prov-1",
		Roles:      []string{identity.RoleProviderAdmin},
	}, nil
}

func setupRouter(uc UseCases) http.Handler {
	r := chi.NewRouter()
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(middleware.RequireAuth(stubVerifier{}))
		New(uc).Register(api)
	})
	return r
}

func doRequest(h http.Handler, method, path, body string, auth bool) *httptest.ResponseRecorder {
	var buf *bytes.Buffer
	if body != "" {
		buf = bytes.NewBufferString(body)
	} else {
		buf = &bytes.Buffer{}
	}
	req := httptest.NewRequest(method, path, buf)
	if auth {
		req.Header.Set("Authorization", "Bearer valid-token")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTenantHandlerEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	uc := &stubUseCases{
		plans: []domaintenant.PermissionPlan{
			{Code: domaintenant.PlanFullyManaged, Name: "Fully managed", SortOrder: 1},
		},
		tenant: domaintenant.Tenant{
			ID:         "ten-1",
			ProviderID: "prov-1",
			Code:       "SAOMAI01",
			Name:       "Sao Mai",
			Status:     domaintenant.StatusActive,
			PlanCode:   domaintenant.PlanSelfService,
			OwnerEmail: "owner@saomai.vn",
			Stats:      domaintenant.Stats{SiteCount: 5},
			CreatedAt:  now,
			UpdatedAt:  now,
		},
	}
	uc.listPage = port.Page[domaintenant.Tenant]{
		Items:       []domaintenant.Tenant{uc.tenant},
		Total:       1,
		PageRequest: port.PageRequest{Limit: 10, Offset: 0},
	}
	router := setupRouter(uc)

	// Missing auth -> 401
	if rec := doRequest(router, http.MethodGet, "/api/v1/permission-plans", "", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated got %d, want 401", rec.Code)
	}

	// List plans -> 200
	rec := doRequest(router, http.MethodGet, "/api/v1/permission-plans", "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET permission-plans got %d: %s", rec.Code, rec.Body.String())
	}

	// List tenants with query params -> 200
	rec = doRequest(router, http.MethodGet, "/api/v1/providers/prov-1/tenants?limit=10&offset=0&search=Sao&status=active&planCode=self_service&sortBy=name&sortOrder=asc", "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET tenants got %d: %s", rec.Code, rec.Body.String())
	}
	if uc.lastFilter.Search != "Sao" || uc.lastFilter.Status != domaintenant.StatusActive || uc.lastFilter.PlanCode != domaintenant.PlanSelfService || uc.lastPage.Limit != 10 {
		t.Fatalf("unexpected parsed filter/page: filter=%+v page=%+v", uc.lastFilter, uc.lastPage)
	}

	// Invalid status query -> 400
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers/prov-1/tenants?status=unknown", "", true); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status got %d, want 400", rec.Code)
	}

	// Create tenant -> 201
	rec = doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants", `{"name":"Sao Mai","code":"SAOMAI01","planCode":"self_service","ownerEmail":"owner@saomai.vn"}`, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST tenants got %d: %s", rec.Code, rec.Body.String())
	}
	var resp tenantResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID != "ten-1" || resp.Stats.SiteCount != 5 {
		t.Fatalf("unexpected DTO response: %+v", resp)
	}

	// Unknown JSON field rejected -> 400
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants", `{"name":"Sao Mai","extraField":true}`, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}

	// Get, Update, Lock, Unlock (empty & {}), Resend invitation
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers/prov-1/tenants/ten-1", "", true); rec.Code != http.StatusOK {
		t.Fatalf("GET tenant got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPut, "/api/v1/providers/prov-1/tenants/ten-1", `{"name":"Sao Mai 2","planCode":"co_managed"}`, true); rec.Code != http.StatusOK {
		t.Fatalf("PUT tenant got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants/ten-1/lock", `{"confirmName":"Sao Mai"}`, true); rec.Code != http.StatusOK || uc.lastLock != "Sao Mai" {
		t.Fatalf("POST lock got %d confirm=%q", rec.Code, uc.lastLock)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants/ten-1/unlock", "", true); rec.Code != http.StatusOK {
		t.Fatalf("POST unlock empty body got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants/ten-1/unlock", `{}`, true); rec.Code != http.StatusOK {
		t.Fatalf("POST unlock {} got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/tenants/ten-1/resend-invitation", "", true); rec.Code != http.StatusNoContent {
		t.Fatalf("POST resend-invitation got %d", rec.Code)
	}

	// Error mapping -> 404
	uc.err = domaintenant.ErrNotFound
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers/prov-1/tenants/ten-404", "", true); rec.Code != http.StatusNotFound {
		t.Fatalf("not found got %d, want 404", rec.Code)
	}
}
