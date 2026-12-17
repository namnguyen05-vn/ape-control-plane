package identity

import "time"

// Session is the identity carried by a verified access token.
type Session struct {
	TokenID    string
	UserID     string
	Username   string
	ProviderID string
	TenantID   string
	Roles      []string
	ActiveRole string
	ExpiresAt  time.Time
}

// Principal is the authenticated actor passed to every use case.
type Principal struct {
	UserID      string
	Username    string
	ProviderID  string
	TenantID    string
	ActiveRole  string
	Roles       []string
	Permissions []Permission
	CrossTenant bool
}

// Has reports whether the principal holds perm (exact match or wildcard).
func (p Principal) Has(perm Permission) bool {
	for _, granted := range p.Permissions {
		if granted == PermAll || granted == perm {
			return true
		}
	}
	return false
}

// Require returns ErrPermissionDenied unless the principal holds perm.
func (p Principal) Require(perm Permission) error {
	if !p.Has(perm) {
		return ErrPermissionDenied
	}
	return nil
}

// CanAccessTenant reports whether the principal may act on the exact tenantID.
func (p Principal) CanAccessTenant(tenantID string) bool {
	return p.CrossTenant || (tenantID != "" && p.TenantID == tenantID)
}

// RequireTenant returns ErrTenantAccessDenied unless the principal may act on tenantID.
func (p Principal) RequireTenant(tenantID string) error {
	if !p.CanAccessTenant(tenantID) {
		return ErrTenantAccessDenied
	}
	return nil
}

// ResolveTenant defaults an empty tenant to the principal's own and checks access.
func (p Principal) ResolveTenant(requested string) (string, error) {
	if requested == "" {
		requested = p.TenantID
	}
	if err := p.RequireTenant(requested); err != nil {
		return "", err
	}
	return requested, nil
}

// IsTenantScoped reports whether the principal is bound to a single tenant
// and therefore barred from provider- and system-level operations.
func (p Principal) IsTenantScoped() bool {
	return !p.CrossTenant && p.TenantID != ""
}

// IsSystemScoped reports whether the principal operates at the platform/system level
// (either CrossTenant or an unscoped system role with neither ProviderID nor TenantID).
func (p Principal) IsSystemScoped() bool {
	return p.CrossTenant || (p.ProviderID == "" && p.TenantID == "")
}

// RequireSystem returns ErrPermissionDenied unless the principal operates at system scope.
func (p Principal) RequireSystem() error {
	if !p.IsSystemScoped() {
		return ErrPermissionDenied
	}
	return nil
}

// CanAccessProvider reports whether the principal may act on the exact providerID.
// Tenant-scoped principals cannot perform provider-level actions.
func (p Principal) CanAccessProvider(providerID string) bool {
	return p.CrossTenant || (!p.IsTenantScoped() && providerID != "" && p.ProviderID == providerID)
}

// RequireProvider returns ErrProviderAccessDenied unless the principal may act on providerID.
func (p Principal) RequireProvider(providerID string) error {
	if !p.CanAccessProvider(providerID) {
		return ErrProviderAccessDenied
	}
	return nil
}

// ResolveProvider defaults an empty provider to the principal's own and checks access.
func (p Principal) ResolveProvider(requested string) (string, error) {
	if requested == "" {
		requested = p.ProviderID
	}
	if err := p.RequireProvider(requested); err != nil {
		return "", err
	}
	return requested, nil
}
