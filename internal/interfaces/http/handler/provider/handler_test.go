package provider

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
	domainprovider "ape-control-plane/internal/domain/provider"
	"ape-control-plane/internal/interfaces/http/middleware"

	"github.com/go-chi/chi/v5"
)

type stubVerifier struct{}

func (stubVerifier) Verify(raw string) (identity.Principal, error) {
	if raw != "valid-token" {
		return identity.Principal{}, identity.ErrInvalidToken
	}
	return identity.Principal{
		UserID:      "sys-1",
		CrossTenant: true,
		Permissions: []identity.Permission{identity.PermAll},
	}, nil
}

type stubUseCases struct {
	listPage   port.Page[domainprovider.Provider]
	prov       domainprovider.Provider
	err        error
	lastFilter domainprovider.ListFilter
	lastPage   port.PageRequest
	lastLock   string
}

func (s *stubUseCases) List(_ context.Context, _ identity.Principal, filter domainprovider.ListFilter, page port.PageRequest) (port.Page[domainprovider.Provider], error) {
	s.lastFilter = filter
	s.lastPage = page
	return s.listPage, s.err
}

func (s *stubUseCases) Get(_ context.Context, _ identity.Principal, _ string) (domainprovider.Provider, error) {
	return s.prov, s.err
}

func (s *stubUseCases) Create(_ context.Context, _ identity.Principal, _ domainprovider.CreateInput) (domainprovider.Provider, error) {
	return s.prov, s.err
}

func (s *stubUseCases) Update(_ context.Context, _ identity.Principal, _ string, _ domainprovider.UpdateInput) (domainprovider.Provider, error) {
	return s.prov, s.err
}

func (s *stubUseCases) Lock(_ context.Context, _ identity.Principal, _, confirmName string) (domainprovider.Provider, error) {
	s.lastLock = confirmName
	return s.prov, s.err
}

func (s *stubUseCases) Unlock(_ context.Context, _ identity.Principal, _ string) (domainprovider.Provider, error) {
	return s.prov, s.err
}

func (s *stubUseCases) Delete(_ context.Context, _ identity.Principal, _, _ string) error {
	return s.err
}

func (s *stubUseCases) ResendOwnerInvitation(_ context.Context, _ identity.Principal, _ string) error {
	return s.err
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
	buf := &bytes.Buffer{}
	if body != "" {
		buf = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, buf)
	if auth {
		req.Header.Set("Authorization", "Bearer valid-token")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProviderHandlerEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	uc := &stubUseCases{
		prov: domainprovider.Provider{
			ID:         "prov-1",
			Code:       "ALPHA01",
			Name:       "Alpha Network Services",
			Status:     domainprovider.StatusActive,
			OwnerEmail: "admin@alpha.com",
			Address:    "285 CMT8",
			Stats:      domainprovider.Stats{TenantCount: 4},
			CreatedAt:  now,
			UpdatedAt:  now,
		},
	}
	uc.listPage = port.Page[domainprovider.Provider]{
		Items:       []domainprovider.Provider{uc.prov},
		Total:       1,
		PageRequest: port.PageRequest{Limit: 10, Offset: 0},
	}
	router := setupRouter(uc)

	// Missing auth -> 401
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers", "", false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated got %d, want 401", rec.Code)
	}

	// List providers with query params + date-only createdTo -> 200
	rec := doRequest(router, http.MethodGet, "/api/v1/providers?limit=10&offset=0&search=Alpha&status=active&licenseState=valid&createdFrom=2026-12-01&createdTo=2026-12-17&sortBy=name&sortOrder=asc", "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET providers got %d: %s", rec.Code, rec.Body.String())
	}
	if uc.lastFilter.Search != "Alpha" || uc.lastFilter.Status != domainprovider.StatusActive || uc.lastFilter.LicenseState != domainprovider.LicenseValid || uc.lastPage.Limit != 10 {
		t.Fatalf("unexpected parsed filter/page: filter=%+v page=%+v", uc.lastFilter, uc.lastPage)
	}
	if uc.lastFilter.CreatedTo == nil || uc.lastFilter.CreatedTo.Hour() != 23 || uc.lastFilter.CreatedTo.Minute() != 59 {
		t.Fatalf("expected date-only createdTo to expand to end-of-day, got %v", uc.lastFilter.CreatedTo)
	}

	// Invalid status & licenseState query -> 400
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers?status=unknown", "", true); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid status got %d, want 400", rec.Code)
	}
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers?licenseState=unknown", "", true); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid licenseState got %d, want 400", rec.Code)
	}

	// Create provider -> 201
	rec = doRequest(router, http.MethodPost, "/api/v1/providers", `{"name":"Alpha Network Services","code":"ALPHA01","ownerEmail":"admin@alpha.com","address":"285 CMT8"}`, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST providers got %d: %s", rec.Code, rec.Body.String())
	}
	var resp providerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.ID != "prov-1" || resp.Stats.TenantCount != 4 || resp.Stats.License.State != "none" {
		t.Fatalf("unexpected DTO response: %+v", resp)
	}

	// Unknown JSON field rejected -> 400
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers", `{"name":"Alpha","extraField":true}`, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}

	// Get, Update, Lock, Unlock (empty & {}), Resend invitation
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers/prov-1", "", true); rec.Code != http.StatusOK {
		t.Fatalf("GET provider got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPut, "/api/v1/providers/prov-1", `{"name":"Alpha 2","address":"Hanoi"}`, true); rec.Code != http.StatusOK {
		t.Fatalf("PUT provider got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/lock", `{"confirmName":"Alpha Network Services"}`, true); rec.Code != http.StatusOK || uc.lastLock != "Alpha Network Services" {
		t.Fatalf("POST lock got %d confirm=%q", rec.Code, uc.lastLock)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/unlock", "", true); rec.Code != http.StatusOK {
		t.Fatalf("POST unlock empty body got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/unlock", `{}`, true); rec.Code != http.StatusOK {
		t.Fatalf("POST unlock {} got %d", rec.Code)
	}
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-1/resend-invitation", "", true); rec.Code != http.StatusNoContent {
		t.Fatalf("POST resend-invitation got %d", rec.Code)
	}

	// Error mappings -> 404, 409
	uc.err = domainprovider.ErrNotFound
	if rec := doRequest(router, http.MethodGet, "/api/v1/providers/prov-404", "", true); rec.Code != http.StatusNotFound {
		t.Fatalf("not found got %d, want 404", rec.Code)
	}
	uc.err = domainprovider.ErrInternalProtected
	if rec := doRequest(router, http.MethodPost, "/api/v1/providers/prov-internal/lock", `{"confirmName":"Operator Internal"}`, true); rec.Code != http.StatusConflict {
		t.Fatalf("internal protected got %d, want 409", rec.Code)
	}
}
