package port

import (
	"context"
	"time"

	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/domain/provider"
	"ape-control-plane/internal/domain/tenant"
)

// UserRepository persists users.
type UserRepository interface{}

// ProviderReader locks the parent before checking its state or writing children.
type ProviderReader interface {
	GetByIDForUpdate(ctx context.Context, id string) (provider.Provider, error)
}

// ProviderRepository persists providers.
type ProviderRepository interface {
	ProviderReader
	List(ctx context.Context, filter provider.ListFilter, page PageRequest) (Page[provider.Provider], error)
	GetByID(ctx context.Context, id string) (provider.Provider, error)
	Create(ctx context.Context, p provider.Provider) error
	SetOwnerUserID(ctx context.Context, providerID, ownerUserID string) error
	Update(ctx context.Context, p provider.Provider) error
	UpdateStatus(ctx context.Context, p provider.Provider) error
	SoftDelete(ctx context.Context, id, deletedBy string, deletedAt time.Time) error
}

// TenantRepository persists tenants and permission plans.
type TenantRepository interface {
	ListPlans(ctx context.Context) ([]tenant.PermissionPlan, error)
	ListByProvider(ctx context.Context, providerID string, filter tenant.ListFilter, page PageRequest) (Page[tenant.Tenant], error)
	GetByID(ctx context.Context, providerID, tenantID string) (tenant.Tenant, error)
	Create(ctx context.Context, t tenant.Tenant) error
	SetOwnerUserID(ctx context.Context, providerID, tenantID, ownerUserID string) error
	Update(ctx context.Context, t tenant.Tenant) error
	UpdateStatus(ctx context.Context, t tenant.Tenant) error
	SoftDelete(ctx context.Context, providerID, tenantID, deletedBy string, deletedAt time.Time) error
}

// ProviderDependencies counts active child resources that block provider deletion.
type ProviderDependencies struct {
	Tenants int
	APs     int
}

// HasAny reports whether any blocking resource exists.
func (d ProviderDependencies) HasAny() bool {
	return d.Tenants > 0 || d.APs > 0
}

// ProviderDependencyChecker inspects whether a provider can be safely soft-deleted.
type ProviderDependencyChecker interface {
	CheckProviderDependencies(ctx context.Context, providerID string) (ProviderDependencies, error)
}

// TenantDependencies counts active child resources that block tenant deletion.
type TenantDependencies struct {
	Sites int
	APs   int
}

// HasAny reports whether any blocking resource exists.
func (d TenantDependencies) HasAny() bool {
	return d.Sites > 0 || d.APs > 0
}

// TenantDependencyChecker inspects whether a tenant can be safely soft-deleted.
type TenantDependencyChecker interface {
	CheckTenantDependencies(ctx context.Context, providerID, tenantID string) (TenantDependencies, error)
}

// ProviderMetricsReader returns aggregated operational metrics for providers.
type ProviderMetricsReader interface {
	GetProviderStats(ctx context.Context, providerIDs []string) (map[string]provider.Stats, error)
}

// TenantMetricsReader returns aggregated operational metrics for tenants.
type TenantMetricsReader interface {
	GetTenantStats(ctx context.Context, tenantIDs []string) (map[string]tenant.Stats, error)
}

// OwnerProvisionRequest describes the first owner account to create alongside a Provider or Tenant.
type OwnerProvisionRequest struct {
	Email      string
	ScopeType  identity.ScopeType
	ProviderID string
	TenantID   string
}

// OwnerProvisionResult returns the created owner user ID and invitation details for email dispatch.
type OwnerProvisionResult struct {
	UserID       string
	InvitationID string
	RawToken     string
	ExpiresAt    time.Time
}

// OwnerInvitation represents a persisted owner invitation record.
type OwnerInvitation struct {
	ID         string
	UserID     string
	ScopeType  identity.ScopeType
	ProviderID string
	TenantID   string
	Email      string
	Status     identity.InvitationStatus
	Attempts   int
	LastError  string
	ExpiresAt  time.Time
}

// UserProvisioner creates and manages first-owner accounts and their invitations.
type UserProvisioner interface {
	ProvisionOwner(ctx context.Context, req OwnerProvisionRequest, now time.Time) (OwnerProvisionResult, error)
	GetPendingOwnerInvitation(ctx context.Context, scopeType identity.ScopeType, providerID, tenantID string) (OwnerInvitation, error)
	RegenerateInvitationToken(ctx context.Context, invitationID string, now time.Time) (OwnerProvisionResult, error)
	MarkInvitationSent(ctx context.Context, invitationID string, sentAt time.Time) error
	MarkInvitationFailed(ctx context.Context, invitationID, errMsg string, now time.Time) error
}

// PasswordVerifier re-authenticates the acting user's password for destructive actions.
type PasswordVerifier interface {
	VerifyPassword(ctx context.Context, userID, password string) error
}
