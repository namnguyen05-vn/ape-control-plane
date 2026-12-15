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
