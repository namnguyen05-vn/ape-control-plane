package identity

import (
	"slices"
	"testing"
)

func TestPermissionsFollowActiveRole(t *testing.T) {
	p := DefaultRolePolicy()
	viewerSession := p.Permissions(RoleViewer, []string{RoleTenantAdmin, RoleViewer})
	if slices.Contains(viewerSession, PermUsersManage) {
		t.Fatalf("a viewer session must not inherit tenant_admin permissions: %v", viewerSession)
	}
	allRoles := p.Permissions("", []string{RoleTenantAdmin, RoleViewer})
	if !slices.Contains(allRoles, PermUsersManage) {
		t.Fatalf("without an active role every held role applies: %v", allRoles)
	}
}

func TestOnlySuperAdminIsCrossTenant(t *testing.T) {
	p := DefaultRolePolicy()
	for role, want := range map[string]bool{
		RoleSuperAdmin: true, RoleOwner: false, RoleTenantAdmin: false, RoleViewer: false,
	} {
		if got := p.CrossTenant(role, []string{role}); got != want {
			t.Errorf("CrossTenant(%s) = %v, want %v", role, got, want)
		}
	}
}

func TestCanGrant(t *testing.T) {
	p := DefaultRolePolicy()
	principal := func(role string) Principal {
		return p.PrincipalFor(Session{UserID: "u", TenantID: "t", ActiveRole: role, Roles: []string{role}})
	}
	cases := []struct {
		actor string
		grant string
		want  bool
	}{
		{RoleTenantAdmin, RoleOperator, true},
		{RoleTenantAdmin, RoleTenantAdmin, true},
		{RoleTenantAdmin, RoleOwner, false},
		{RoleTenantAdmin, RoleSuperAdmin, false},
		{RoleOwner, RoleOwner, true},
		{RoleOwner, RoleSuperAdmin, false},
		{RoleSuperAdmin, RoleSuperAdmin, true},
		{RoleOperator, RoleTenantAdmin, false},
		{RoleSuperAdmin, "Viewer", false},
	}
	for _, c := range cases {
		if got := p.CanGrant(principal(c.actor), []string{c.grant}); got != c.want {
			t.Errorf("%s granting %s = %v, want %v", c.actor, c.grant, got, c.want)
		}
	}
}

func TestPrincipalTenantAccess(t *testing.T) {
	p := Principal{TenantID: "t1"}
	if _, err := p.ResolveTenant(""); err != nil {
		t.Fatalf("empty tenant must default to own tenant: %v", err)
	}
	if _, err := p.ResolveTenant("t2"); err != ErrTenantAccessDenied {
		t.Fatalf("other tenant must be denied, got %v", err)
	}
	if !(Principal{CrossTenant: true}).CanAccessTenant("any") {
		t.Fatal("cross-tenant principal must access any tenant")
	}
}

func TestPrincipalProviderAccess(t *testing.T) {
	p := Principal{ProviderID: "p1"}
	if p.IsTenantScoped() {
		t.Fatal("provider-scoped principal must not report IsTenantScoped")
	}
	got, err := p.ResolveProvider("")
	if err != nil || got != "p1" {
		t.Fatalf("empty provider must default to own provider, got %q err %v", got, err)
	}
	if _, err := p.ResolveProvider("p2"); err != ErrProviderAccessDenied {
		t.Fatalf("other provider must be denied, got %v", err)
	}
	tenantScoped := Principal{ProviderID: "p1", TenantID: "t1"}
	if !tenantScoped.IsTenantScoped() {
		t.Fatal("tenant-scoped principal must report IsTenantScoped")
	}
	if tenantScoped.CanAccessProvider("p1") {
		t.Fatal("tenant-scoped principal must not access provider-level operations")
	}
	if err := tenantScoped.RequireProvider("p1"); err != ErrProviderAccessDenied {
		t.Fatalf("tenant-scoped RequireProvider got %v, want ErrProviderAccessDenied", err)
	}
	if !(Principal{CrossTenant: true}).CanAccessProvider("any") {
		t.Fatal("cross-tenant principal must access any provider")
	}
}

func TestProviderRolePermissions(t *testing.T) {
	p := DefaultRolePolicy()
	admin := p.PrincipalFor(Session{UserID: "u1", ProviderID: "p1", Roles: []string{RoleProviderAdmin}})
	for _, perm := range []Permission{PermTenantsRead, PermTenantsWrite, PermTenantsLock, PermTenantsDelete, PermPlansRead} {
		if !admin.Has(perm) {
			t.Errorf("provider_admin must have %s", perm)
		}
	}
	if admin.Has(PermProvidersWrite) || admin.CrossTenant {
		t.Errorf("provider_admin must not have system provider write or cross-tenant access")
	}

	helpdesk := p.PrincipalFor(Session{UserID: "u2", ProviderID: "p1", Roles: []string{RoleProviderHelpdesk}})
	if !helpdesk.Has(PermTenantsRead) || helpdesk.Has(PermTenantsWrite) || helpdesk.Has(PermTenantsLock) || helpdesk.Has(PermTenantsDelete) {
		t.Errorf("provider_helpdesk must have read-only tenant permissions: %+v", helpdesk.Permissions)
	}

	noc := p.PrincipalFor(Session{UserID: "u3", Roles: []string{RoleNOCOperator}})
	if !noc.Has(PermProvidersRead) || noc.Has(PermProvidersWrite) || noc.Has(PermProvidersLock) || noc.Has(PermProvidersDelete) {
		t.Errorf("noc_operator must have read-only provider permissions: %+v", noc.Permissions)
	}
}

func TestPrincipalSystemScope(t *testing.T) {
	p := DefaultRolePolicy()

	superAdmin := p.PrincipalFor(Session{UserID: "u1", Roles: []string{RoleSuperAdmin}})
	if !superAdmin.IsSystemScoped() || superAdmin.RequireSystem() != nil {
		t.Fatal("super_admin must be system-scoped")
	}

	noc := p.PrincipalFor(Session{UserID: "u2", Roles: []string{RoleNOCOperator}})
	if !noc.IsSystemScoped() || noc.RequireSystem() != nil {
		t.Fatal("noc_operator without provider/tenant must be system-scoped")
	}

	provAdmin := p.PrincipalFor(Session{UserID: "u3", ProviderID: "p1", Roles: []string{RoleProviderAdmin}})
	if provAdmin.IsSystemScoped() || provAdmin.RequireSystem() != ErrPermissionDenied {
		t.Fatal("provider_admin must not be system-scoped")
	}

	provOwner := p.PrincipalFor(Session{UserID: "u4", ProviderID: "p1", Roles: []string{RoleOwner}})
	if provOwner.IsSystemScoped() || provOwner.RequireSystem() != ErrPermissionDenied {
		t.Fatal("provider-scoped owner must not be system-scoped despite PermAll")
	}

	tenantOwner := p.PrincipalFor(Session{UserID: "u5", ProviderID: "p1", TenantID: "t1", Roles: []string{RoleOwner}})
	if tenantOwner.IsSystemScoped() || tenantOwner.RequireSystem() != ErrPermissionDenied {
		t.Fatal("tenant-scoped owner must not be system-scoped despite PermAll")
	}
}
