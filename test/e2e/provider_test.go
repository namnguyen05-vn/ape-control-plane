package e2e

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"ape-control-plane/internal/bootstrap"
	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/domain/provider"
)

func TestProviderBearerScope(t *testing.T) {
	c := newOrgContainer(t)
	api := bootstrap.NewAPIHandler(c)
	path := "/api/v1/providers"
	for _, tc := range []struct {
		name, providerID, tenantID string
		want                       int
	}{
		{"anonymous", "", "", http.StatusUnauthorized},
		{"super admin", "", "", http.StatusOK},
		{"provider owner", provider.InternalProviderID, "", http.StatusForbidden},
		{"tenant owner", provider.InternalProviderID, "tenant", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			if tc.name != "anonymous" {
				role := identity.RoleOwner
				if tc.name == "super admin" {
					role = identity.RoleSuperAdmin
				}
				token, err := c.Tokens.Issue(identity.Session{
					UserID: "owner", ProviderID: tc.providerID, TenantID: tc.tenantID, Roles: []string{role},
				})
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+token)
			}
			rec := httptest.NewRecorder()
			api.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("GET %s got %d, want %d: %s", path, rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

func TestProviderLockPreservesTenantLocksAndBlocksDelete(t *testing.T) {
	f := newOrgFixture(t)
	a := f.parent
	active := f.addTenant(a, "LIVE", "active")
	locked := f.addTenant(a, "LOCKED", "locked")
	tenantLocker := f.addProvider()
	f.exec("UPDATE tenants SET locked_at='2026-01-01T00:00:00Z', locked_by=$2 WHERE id=$1", locked, tenantLocker)
	checkTenantLocks := func() {
		t.Helper()
		f.check("SELECT status='active' AND locked_at IS NULL AND locked_by IS NULL FROM tenants WHERE id=$1", active)
		f.check("SELECT status='locked' AND locked_at='2026-01-01T00:00:00Z' AND locked_by=$2 FROM tenants WHERE id=$1", locked, tenantLocker)
	}
	removed := f.addTenant(a, "REMOVED", "active")
	other := f.addTenant(f.addProvider(), "OTHER", "active")
	f.exec("UPDATE tenants SET deleted_at=now() WHERE id=$1", removed)

	f.request("DELETE", a, deleteBody, 409)
	f.request("POST", a+"/lock", `{"confirmName":"My Provider"}`, 200)
	checkTenantLocks()
	f.check("SELECT status='active' AND is_delete FROM tenants WHERE id=$1", removed)
	f.check("SELECT status='active' FROM tenants WHERE id=$1", other)
	f.request("DELETE", a, deleteBody, 409)
	f.check("SELECT NOT is_delete AND status='locked' FROM providers WHERE id=$1", a)

	f.request("POST", a+"/unlock", "", 200)
	checkTenantLocks()
	f.check("SELECT status='active' AND locked_at IS NULL AND locked_by IS NULL FROM providers WHERE id=$1", a)
	f.exec("UPDATE tenants SET deleted_at=now() WHERE provider_id=$1 AND NOT is_delete", a)
	f.request("DELETE", a, `{"password":"wrong"}`, 400)
	f.request("DELETE", a, deleteBody, 204)
	f.check("SELECT is_delete AND deleted_at IS NOT NULL AND deleted_by=$2 FROM providers WHERE id=$1", a, f.actor)
	f.request("DELETE", a, deleteBody, 404)
	f.request("POST", a+"/lock", `{"confirmName":"My Provider"}`, 404)
	f.request("DELETE", provider.InternalProviderID, deleteBody, 409)
}

func TestEmptyProviderLifecycle(t *testing.T) {
	f := newOrgFixture(t)
	f.request("POST", f.parent+"/lock", `{"confirmName":"My Provider"}`, 200)
	f.request("POST", f.parent+"/unlock", "", 200)
	f.request("DELETE", f.parent, deleteBody, 204)
}
