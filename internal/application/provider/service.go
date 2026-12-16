// Package provider implements the Provider management use cases.
package provider

import (
	"context"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	domainprovider "ape-control-plane/internal/domain/provider"
)

// Service orchestrates Provider use cases across persistence, provisioning, and notification ports.
type Service struct {
	tx          port.Transactor
	providers   port.ProviderRepository
	metrics     port.ProviderMetricsReader
	deps        port.ProviderDependencyChecker
	provisioner port.UserProvisioner
	passwords   port.PasswordVerifier
	mailer      port.InvitationMailer
}

// NewService constructs a Provider Service with all required ports.
func NewService(
	tx port.Transactor,
	providers port.ProviderRepository,
	metrics port.ProviderMetricsReader,
	deps port.ProviderDependencyChecker,
	provisioner port.UserProvisioner,
	passwords port.PasswordVerifier,
	mailer port.InvitationMailer,
) *Service {
	return &Service{
		tx:          tx,
		providers:   providers,
		metrics:     metrics,
		deps:        deps,
		provisioner: provisioner,
		passwords:   passwords,
		mailer:      mailer,
	}
}

// List returns a paginated, filtered list of providers with aggregated stats.
func (s *Service) List(ctx context.Context, p identity.Principal, filter domainprovider.ListFilter, page port.PageRequest) (port.Page[domainprovider.Provider], error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersRead) and p.CrossTenant, query s.providers.List, enrich with s.metrics.GetProviderStats.
	return port.Page[domainprovider.Provider]{}, apperror.New(apperror.CodeUnavailable, "list providers is not implemented yet")
}

// Get returns a single provider by ID with aggregated stats.
func (s *Service) Get(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersRead), load provider, enrich with s.metrics.GetProviderStats.
	return domainprovider.Provider{}, apperror.New(apperror.CodeUnavailable, "get provider is not implemented yet")
}

// Create creates a provider and its first owner account atomically, then sends an invitation email.
func (s *Service) Create(ctx context.Context, p identity.Principal, in domainprovider.CreateInput) (domainprovider.Provider, error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersWrite), validate domainprovider.NewProvider,
	// run s.tx.WithinTx to provision owner + insert provider, then send invite via s.mailer and update invitation status.
	return domainprovider.Provider{}, apperror.New(apperror.CodeUnavailable, "create provider is not implemented yet")
}

// Update updates mutable provider fields (name, contact, address, description).
func (s *Service) Update(ctx context.Context, p identity.Principal, id string, in domainprovider.UpdateInput) (domainprovider.Provider, error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersWrite), load existing provider, call prov.Update, persist via s.providers.Update.
	return domainprovider.Provider{}, apperror.New(apperror.CodeUnavailable, "update provider is not implemented yet")
}

// Lock locks a non-internal provider after verifying exact name confirmation.
func (s *Service) Lock(ctx context.Context, p identity.Principal, id, confirmName string) (domainprovider.Provider, error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersLock), load provider, call prov.Lock(p.UserID, confirmName, time.Now()), persist via s.providers.UpdateStatus.
	return domainprovider.Provider{}, apperror.New(apperror.CodeUnavailable, "lock provider is not implemented yet")
}

// Unlock restores a locked provider to active status.
func (s *Service) Unlock(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error) {
	// TODO(member-1): enforce p.Require(identity.PermProvidersLock), load provider, call prov.Unlock(time.Now()), persist via s.providers.UpdateStatus.
	return domainprovider.Provider{}, apperror.New(apperror.CodeUnavailable, "unlock provider is not implemented yet")
}

// ResendOwnerInvitation retries sending the owner invitation email if delivery previously failed or is pending.
func (s *Service) ResendOwnerInvitation(ctx context.Context, p identity.Principal, id string) error {
	// TODO(member-1): enforce p.Require(identity.PermProvidersWrite), load provider + pending invitation, regenerate token, send via s.mailer.
	return apperror.New(apperror.CodeUnavailable, "resend provider owner invitation is not implemented yet")
}
