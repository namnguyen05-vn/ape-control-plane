// Package tenant implements the Tenant and Permission Plan use cases.
package tenant

import (
	"context"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	domaintenant "ape-control-plane/internal/domain/tenant"
)

// Service orchestrates Tenant use cases across persistence, provisioning, and notification ports.
type Service struct {
	tx          port.Transactor
	providers   port.ProviderRepository
	tenants     port.TenantRepository
	metrics     port.TenantMetricsReader
	deps        port.TenantDependencyChecker
	provisioner port.UserProvisioner
	passwords   port.PasswordVerifier
	mailer      port.InvitationMailer
}

// NewService constructs a Tenant Service with all required ports.
func NewService(
	tx port.Transactor,
	providers port.ProviderRepository,
	tenants port.TenantRepository,
	metrics port.TenantMetricsReader,
	deps port.TenantDependencyChecker,
	provisioner port.UserProvisioner,
	passwords port.PasswordVerifier,
	mailer port.InvitationMailer,
) *Service {
	return &Service{
		tx:          tx,
		providers:   providers,
		tenants:     tenants,
		metrics:     metrics,
		deps:        deps,
		provisioner: provisioner,
		passwords:   passwords,
		mailer:      mailer,
	}
}

// ListPlans returns all built-in tenant permission plans.
func (s *Service) ListPlans(ctx context.Context, p identity.Principal) ([]domaintenant.PermissionPlan, error) {
	// TODO(member-2): enforce p.Require(identity.PermPlansRead), return s.tenants.ListPlans(ctx).
	return nil, apperror.New(apperror.CodeUnavailable, "list permission plans is not implemented yet")
}

// List returns a paginated, filtered list of tenants within a provider.
func (s *Service) List(ctx context.Context, p identity.Principal, providerID string, filter domaintenant.ListFilter, page port.PageRequest) (port.Page[domaintenant.Tenant], error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsRead) and p.RequireProvider(providerID), query s.tenants.ListByProvider, enrich with s.metrics.GetTenantStats.
	return port.Page[domaintenant.Tenant]{}, apperror.New(apperror.CodeUnavailable, "list tenants is not implemented yet")
}

// Get returns a single tenant within a provider, enriched with stats.
func (s *Service) Get(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsRead) and p.RequireProvider(providerID), load tenant, enrich with s.metrics.GetTenantStats.
	return domaintenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "get tenant is not implemented yet")
}

// Create creates a tenant under an active provider and provisions its first owner account atomically.
func (s *Service) Create(ctx context.Context, p identity.Principal, providerID string, in domaintenant.CreateInput) (domaintenant.Tenant, error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsWrite) and p.RequireProvider(providerID),
	// verify provider exists and is not locked, validate domaintenant.NewTenant, run s.tx.WithinTx to provision owner + insert tenant, then send invite via s.mailer.
	return domaintenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "create tenant is not implemented yet")
}

// Update updates mutable tenant fields (name, planCode, contact, description).
func (s *Service) Update(ctx context.Context, p identity.Principal, providerID, tenantID string, in domaintenant.UpdateInput) (domaintenant.Tenant, error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsWrite) and p.RequireProvider(providerID), load tenant, call ten.Update, persist via s.tenants.Update.
	return domaintenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "update tenant is not implemented yet")
}

// Lock locks a tenant after verifying exact name confirmation.
func (s *Service) Lock(ctx context.Context, p identity.Principal, providerID, tenantID, confirmName string) (domaintenant.Tenant, error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsLock) and p.RequireProvider(providerID), load tenant, call ten.Lock, persist via s.tenants.UpdateStatus.
	return domaintenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "lock tenant is not implemented yet")
}

// Unlock restores a locked tenant to active status.
func (s *Service) Unlock(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error) {
	// TODO(member-2): enforce p.Require(identity.PermTenantsLock) and p.RequireProvider(providerID), load tenant, call ten.Unlock, persist via s.tenants.UpdateStatus.
	return domaintenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "unlock tenant is not implemented yet")
}

// ResendOwnerInvitation retries sending the tenant owner invitation email.
func (s *Service) ResendOwnerInvitation(ctx context.Context, p identity.Principal, providerID, tenantID string) error {
	// TODO(member-2): enforce p.Require(identity.PermTenantsWrite) and p.RequireProvider(providerID), load tenant + pending invitation, regenerate token, send via s.mailer.
	return apperror.New(apperror.CodeUnavailable, "resend tenant owner invitation is not implemented yet")
}
