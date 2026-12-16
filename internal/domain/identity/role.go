package identity

import "ape-control-plane/internal/domain/apperror"

// Built-in role names. Role names are compared exactly (case-sensitive, no trimming).
const (
	RoleSuperAdmin       = "super_admin"
	RoleNOCOperator      = "noc_operator"
	RoleProviderAdmin    = "provider_admin"
	RoleProviderHelpdesk = "provider_helpdesk"
	RoleOwner            = "owner"
	RoleTenantAdmin      = "tenant_admin"
	RoleOperator         = "operator"
	RoleInstaller        = "installer"
	RoleViewer           = "viewer"
)

// RoleDefinition describes what a role grants.
type RoleDefinition struct {
	Permissions []Permission
	// CrossTenant lets holders act on every tenant (platform operators only).
	CrossTenant bool
}

// RolePolicy maps roles to permissions and decides which roles an actor may grant.
type RolePolicy struct {
	roles        map[string]RoleDefinition
	defaultRoles []string
}

// NewRolePolicy builds a policy from role definitions and the default roles of new users.
func NewRolePolicy(roles map[string]RoleDefinition, defaultRoles []string) RolePolicy {
	copied := make(map[string]RoleDefinition, len(roles))
	for name, def := range roles {
		copied[name] = def
	}
	return RolePolicy{roles: copied, defaultRoles: append([]string(nil), defaultRoles...)}
}

// DefaultRolePolicy returns the built-in role catalogue.
func DefaultRolePolicy() RolePolicy {
	read := []Permission{PermHierarchyRead, PermDevicesRead, PermProfilesRead, PermFirmwaresRead}
	installer := append(append([]Permission{}, read...), PermDevicesWrite)
	operator := append(append([]Permission{}, installer...), PermDevicesCommand)
	tenantAdmin := append(append([]Permission{}, operator...),
		PermUsersRead, PermUsersManage, PermHierarchyWrite, PermProfilesWrite)
	nocOperator := append(append([]Permission{}, read...),
		PermProvidersRead, PermPlansRead, PermDevicesCommand)
	providerHelpdesk := append(append([]Permission{}, read...),
		PermTenantsRead, PermPlansRead, PermDevicesCommand)
	providerAdmin := append(append([]Permission{}, tenantAdmin...),
		PermTenantsRead, PermTenantsWrite, PermTenantsLock, PermTenantsDelete, PermPlansRead)

	return NewRolePolicy(map[string]RoleDefinition{
		RoleSuperAdmin:       {Permissions: []Permission{PermAll}, CrossTenant: true},
		RoleNOCOperator:      {Permissions: nocOperator},
		RoleProviderAdmin:    {Permissions: providerAdmin},
		RoleProviderHelpdesk: {Permissions: providerHelpdesk},
		RoleOwner:            {Permissions: []Permission{PermAll}},
		RoleTenantAdmin:      {Permissions: tenantAdmin},
		RoleOperator:         {Permissions: operator},
		RoleInstaller:        {Permissions: installer},
		RoleViewer:           {Permissions: read},
	}, []string{RoleViewer})
}

// DefaultRoles returns the roles given to a new user that specifies none.
func (p RolePolicy) DefaultRoles() []string { return append([]string(nil), p.defaultRoles...) }

// Validate rejects unknown role names.
func (p RolePolicy) Validate(roles []string) error {
	for _, r := range roles {
		if _, ok := p.roles[r]; !ok {
			return apperror.Invalid("roles", "unknown role \""+r+"\"")
		}
	}
	return nil
}

// effective returns the active role alone when set, otherwise every held role.
func effective(activeRole string, roles []string) []string {
	if activeRole != "" {
		return []string{activeRole}
	}
	return roles
}

// Permissions resolves the deduplicated permissions of the effective role set.
func (p RolePolicy) Permissions(activeRole string, roles []string) []Permission {
	seen := make(map[Permission]struct{})
	out := make([]Permission, 0)
	for _, role := range effective(activeRole, roles) {
		for _, perm := range p.roles[role].Permissions {
			if _, dup := seen[perm]; !dup {
				seen[perm] = struct{}{}
				out = append(out, perm)
			}
		}
	}
	return out
}

// CrossTenant reports whether the effective role set may act on every tenant.
func (p RolePolicy) CrossTenant(activeRole string, roles []string) bool {
	for _, role := range effective(activeRole, roles) {
		if p.roles[role].CrossTenant {
			return true
		}
	}
	return false
}

// PrincipalFor builds the authenticated actor of a session.
func (p RolePolicy) PrincipalFor(s Session) Principal {
	return Principal{
		UserID:      s.UserID,
		Username:    s.Username,
		ProviderID:  s.ProviderID,
		TenantID:    s.TenantID,
		ActiveRole:  s.ActiveRole,
		Roles:       append([]string(nil), s.Roles...),
		Permissions: p.Permissions(s.ActiveRole, s.Roles),
		CrossTenant: p.CrossTenant(s.ActiveRole, s.Roles),
	}
}

// CanGrant reports whether actor may assign roles to another user: every granted
// permission must already be held by the actor, and only cross-tenant actors may
// grant cross-tenant roles. This blocks privilege escalation via user creation.
func (p RolePolicy) CanGrant(actor Principal, roles []string) bool {
	for _, role := range roles {
		def, ok := p.roles[role]
		if !ok || (def.CrossTenant && !actor.CrossTenant) {
			return false
		}
		for _, perm := range def.Permissions {
			if !actor.Has(perm) {
				return false
			}
		}
	}
	return true
}
