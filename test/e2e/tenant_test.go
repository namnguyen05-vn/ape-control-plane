package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ape-control-plane/internal/bootstrap"
	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/domain/provider"
)

func TestTenantBearerScope(t *testing.T) {
	c := newOrgContainer(t)
	api := bootstrap.NewAPIHandler(c)
	path := "/api/v1/providers/" + provider.InternalProviderID + "/tenants"
	for _, tc := range []struct {
		name, providerID, tenantID string
		want                       int
	}{
		{"anonymous", "", "", http.StatusUnauthorized},
		{"super admin", "", "", http.StatusOK},
		{"provider owner", provider.InternalProviderID, "", http.StatusOK},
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

const tenantCreateBody = `{"name":"My Tenant","code":"NEW","planCode":"self_service","ownerEmail":"new@example.org"}`

func TestTenantMutationsRespectProviderState(t *testing.T) {
	f := newOrgFixture(t)
	id := f.addTenant(f.parent, "ONE", "locked")
	sibling := f.addTenant(f.parent, "TWO", "active")
	path := f.parent + "/tenants/" + id
	f.exec("UPDATE providers SET status='locked' WHERE id=$1", f.parent)
	checkWrites := func(want int) {
		t.Helper()
		f.request("POST", f.parent+"/tenants", tenantCreateBody, want)
		f.request("PUT", path, `{"name":"Changed","planCode":"co_managed"}`, want)
		f.request("POST", path+"/lock", `{"confirmName":"My Tenant"}`, want)
		f.request("POST", path+"/unlock", "", want)
		f.request("DELETE", path, deleteBody, want)
	}
	checkWrites(409)
	f.check("SELECT status='locked' AND name='My Tenant' AND NOT is_delete FROM tenants WHERE id=$1", id)
	f.exec("UPDATE providers SET status='active' WHERE id=$1", f.parent)
	f.request("DELETE", f.addProvider()+"/tenants/"+id, deleteBody, 404)
	f.request("DELETE", path, `{"password":"wrong"}`, 400)
	f.request("DELETE", path, deleteBody, 204)
	f.check("SELECT is_delete AND deleted_at IS NOT NULL AND deleted_by=$2 FROM tenants WHERE id=$1", id, f.actor)
	f.check("SELECT status='active' AND NOT is_delete FROM tenants WHERE id=$1", sibling)
	f.check("SELECT status='active' AND NOT is_delete FROM providers WHERE id=$1", f.parent)
	f.request("DELETE", path, deleteBody, 404)
	f.exec("UPDATE tenants SET deleted_at=now() WHERE id=$1", sibling)
	f.exec("UPDATE providers SET deleted_at=now() WHERE id=$1", f.parent)
	checkWrites(404)
}

func TestTenantCreateWaitsForProviderChange(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		want        int
	}{
		{"lock", "UPDATE providers SET status='locked' WHERE id=$1", 409},
		{"delete", "UPDATE providers SET deleted_at=now() WHERE id=$1", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOrgFixture(t)
			ctx := t.Context()
			tx, err := f.db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, tc.query, f.parent); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", "/api/v1/providers/"+f.parent+"/tenants", strings.NewReader(tenantCreateBody)).WithContext(ctx)
			req.Header.Set("Authorization", "Bearer "+f.token)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { defer close(done); f.handler.ServeHTTP(rec, req) }()
			// Commit only after the create request is waiting on our uncommitted parent change.
			deadline := time.Now().Add(5 * time.Second)
			for {
				var waiting bool
				err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_locks
     WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid)))`).Scan(&waiting)
				if err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				select {
				case <-done:
					t.Fatalf("create completed before parent commit: %d", rec.Code)
				case <-time.After(10 * time.Millisecond):
				}
				if time.Now().After(deadline) {
					t.Fatal("create did not wait for provider change")
				}
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			<-done
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			f.check("SELECT NOT EXISTS(SELECT FROM tenants WHERE provider_id=$1)", f.parent)
		})
	}
}

func TestTenantReadsIncludeProviderLock(t *testing.T) {
	f := newOrgFixture(t)
	active := f.addTenant(f.parent, "LIVE", "active")
	locked := f.addTenant(f.parent, "LOCKED", "locked")
	f.exec("UPDATE tenants SET locked_at='2026-01-01T00:00:00Z' WHERE id=$1", locked)
	f.exec("UPDATE providers SET status='locked', locked_at='2026-02-01T00:00:00Z' WHERE id=$1", f.parent)
	base := "/api/v1/providers/" + f.parent + "/tenants"

	get := func(path string, out any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+f.token)
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d: %s", path, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("decode GET %s: %v", path, err)
		}
	}
	type tenantState struct {
		ID       string
		Status   string
		LockedAt *time.Time
	}
	checkStatus := func(id, want, lockDate string) {
		t.Helper()
		var state tenantState
		get(base+"/"+id, &state)
		if state.Status != want {
			t.Fatalf("got status %q, want %q for tenant %s", state.Status, want, id)
		}
		if (lockDate == "" && state.LockedAt != nil) ||
			(lockDate != "" && (state.LockedAt == nil || state.LockedAt.UTC().Format(time.DateOnly) != lockDate)) {
			t.Fatalf("tenant %s: got lockedAt %v, want date %q", id, state.LockedAt, lockDate)
		}
	}
	checkList := func(status string, ids ...string) {
		t.Helper()
		var page struct {
			Items []tenantState
			Page  struct{ Total int }
		}
		get(base+"?status="+status+"&sortBy=status", &page)
		if len(page.Items) != len(ids) || page.Page.Total != len(ids) {
			t.Fatalf("filter %s: got %d items, total %d, want %d", status, len(page.Items), page.Page.Total, len(ids))
		}
		found := make(map[string]bool, len(page.Items))
		for _, item := range page.Items {
			if item.Status != status {
				t.Fatalf("filter %s returned tenant %s in status %s", status, item.ID, item.Status)
			}
			found[item.ID] = true
		}
		for _, id := range ids {
			if !found[id] {
				t.Fatalf("filter %s is missing tenant %s", status, id)
			}
		}
	}
	checkStatus(active, "locked", "2026-02-01")
	checkStatus(locked, "locked", "2026-01-01")
	checkList("active")
	checkList("locked", active, locked)
	f.exec("UPDATE providers SET status='active', locked_at=NULL WHERE id=$1", f.parent)
	checkStatus(active, "active", "")
	checkStatus(locked, "locked", "2026-01-01")
	checkList("active", active)
	checkList("locked", locked)
}
