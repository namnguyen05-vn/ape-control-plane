// Package provider implements the Provider management use cases.
package provider

import (
	"context"
	"log/slog"
	"time"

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
	now         func() time.Time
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
		now:         time.Now,
	}
}

func (s *Service) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

// List returns a paginated, filtered list of providers with aggregated stats.
func (s *Service) List(ctx context.Context, p identity.Principal, filter domainprovider.ListFilter, page port.PageRequest) (port.Page[domainprovider.Provider], error) {
	if err := p.RequireSystem(); err != nil {
		return port.Page[domainprovider.Provider]{}, err
	}
	if err := p.Require(identity.PermProvidersRead); err != nil {
		return port.Page[domainprovider.Provider]{}, err
	}
	if err := validateListFilter(filter); err != nil {
		return port.Page[domainprovider.Provider]{}, err
	}
	page = page.Normalize()
	result, err := s.providers.List(ctx, filter, page)
	if err != nil {
		return port.Page[domainprovider.Provider]{}, err
	}
	if err := s.enrichSlice(ctx, result.Items); err != nil {
		return port.Page[domainprovider.Provider]{}, err
	}
	return result, nil
}

// Get returns a single provider by ID with aggregated stats.
func (s *Service) Get(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error) {
	if err := p.RequireSystem(); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := p.Require(identity.PermProvidersRead); err != nil {
		return domainprovider.Provider{}, err
	}
	prov, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return domainprovider.Provider{}, err
	}
	if err := s.enrichOne(ctx, &prov); err != nil {
		return domainprovider.Provider{}, err
	}
	return prov, nil
}

// Create creates a provider and its first owner account atomically, then sends an invitation email.
func (s *Service) Create(ctx context.Context, p identity.Principal, in domainprovider.CreateInput) (domainprovider.Provider, error) {
	if err := p.RequireSystem(); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := p.Require(identity.PermProvidersWrite); err != nil {
		return domainprovider.Provider{}, err
	}

	now := s.nowUTC()
	prov, err := domainprovider.NewProvider(in, now)
	if err != nil {
		return domainprovider.Provider{}, err
	}

	var provRes port.OwnerProvisionResult
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.providers.Create(txCtx, prov); err != nil {
			return err
		}
		res, err := s.provisioner.ProvisionOwner(txCtx, port.OwnerProvisionRequest{
			Email:      prov.OwnerEmail,
			ScopeType:  identity.ScopeProvider,
			ProviderID: prov.ID,
		}, now)
		if err != nil {
			return err
		}
		if err := s.providers.SetOwnerUserID(txCtx, prov.ID, res.UserID); err != nil {
			return err
		}
		prov.OwnerUserID = res.UserID
		provRes = res
		return nil
	})
	if err != nil {
		return domainprovider.Provider{}, err
	}

	if s.mailer != nil {
		sendErr := s.mailer.SendOwnerInvitation(ctx, port.OwnerInvitationEmail{
			To:        prov.OwnerEmail,
			OrgName:   prov.Name,
			ScopeType: identity.ScopeProvider,
			Token:     provRes.RawToken,
			ExpiresAt: provRes.ExpiresAt,
		})
		if sendErr != nil {
			if markErr := s.provisioner.MarkInvitationFailed(ctx, provRes.InvitationID, sendErr.Error(), s.nowUTC()); markErr != nil {
				slog.WarnContext(ctx, "mark provider owner invitation failed", "invitationId", provRes.InvitationID, "error", markErr)
			}
		} else if markErr := s.provisioner.MarkInvitationSent(ctx, provRes.InvitationID, s.nowUTC()); markErr != nil {
			slog.WarnContext(ctx, "mark provider owner invitation sent", "invitationId", provRes.InvitationID, "error", markErr)
		}
	}

	prov.Stats.License.State = domainprovider.LicenseNone
	return prov, nil
}

// Update updates mutable provider fields (name, contact, address, description).
func (s *Service) Update(ctx context.Context, p identity.Principal, id string, in domainprovider.UpdateInput) (domainprovider.Provider, error) {
	if err := p.RequireSystem(); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := p.Require(identity.PermProvidersWrite); err != nil {
		return domainprovider.Provider{}, err
	}
	prov, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return domainprovider.Provider{}, err
	}
	if err := prov.Update(in, s.nowUTC()); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := s.providers.Update(ctx, prov); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := s.enrichOne(ctx, &prov); err != nil {
		return domainprovider.Provider{}, err
	}
	return prov, nil
}

// Delete soft-deletes an empty provider. Locked tenants still count as dependencies.
func (s *Service) Delete(ctx context.Context, p identity.Principal, id, password string) error {
	if err := p.RequireSystem(); err != nil {
		return err
	}
	if err := p.Require(identity.PermProvidersDelete); err != nil {
		return err
	}
	if password == "" {
		return domainprovider.ErrPasswordRequired
	}
	if err := s.passwords.VerifyPassword(ctx, p.UserID, password); err != nil {
		return err
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		prov, err := s.providers.GetByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if err := prov.MarkDeleted(p.UserID, s.nowUTC()); err != nil {
			return err
		}
		deps, err := s.deps.CheckProviderDependencies(txCtx, id)
		if err != nil {
			return err
		}
		if deps.HasAny() {
			return domainprovider.ErrHasDependencies
		}
		return s.providers.SoftDelete(txCtx, id, p.UserID, *prov.DeletedAt)
	})
}

// Lock locks a provider and all of its non-deleted tenants.
func (s *Service) Lock(ctx context.Context, p identity.Principal, id, confirmName string) (domainprovider.Provider, error) {
	return s.changeStatus(ctx, p, id, func(prov *domainprovider.Provider) error {
		return prov.Lock(p.UserID, confirmName, s.nowUTC())
	})
}

// Unlock also reactivates tenants that were individually locked before the provider.
func (s *Service) Unlock(ctx context.Context, p identity.Principal, id string) (domainprovider.Provider, error) {
	return s.changeStatus(ctx, p, id, func(prov *domainprovider.Provider) error {
		return prov.Unlock(s.nowUTC())
	})
}

func (s *Service) changeStatus(ctx context.Context, p identity.Principal, id string, change func(*domainprovider.Provider) error) (domainprovider.Provider, error) {
	if err := p.RequireSystem(); err != nil {
		return domainprovider.Provider{}, err
	}
	if err := p.Require(identity.PermProvidersLock); err != nil {
		return domainprovider.Provider{}, err
	}
	var prov domainprovider.Provider
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		prov, err = s.providers.GetByIDForUpdate(txCtx, id)
		if err != nil {
			return err
		}
		if err := change(&prov); err != nil {
			return err
		}
		return s.providers.UpdateStatus(txCtx, prov)
	})
	if err != nil {
		return domainprovider.Provider{}, err
	}
	if err := s.enrichOne(ctx, &prov); err != nil {
		return domainprovider.Provider{}, err
	}
	return prov, nil
}

// ResendOwnerInvitation retries sending the owner invitation email if delivery previously failed or is pending.
func (s *Service) ResendOwnerInvitation(ctx context.Context, p identity.Principal, id string) error {
	if err := p.RequireSystem(); err != nil {
		return err
	}
	if err := p.Require(identity.PermProvidersWrite); err != nil {
		return err
	}
	prov, err := s.providers.GetByID(ctx, id)
	if err != nil {
		return err
	}
	inv, err := s.provisioner.GetPendingOwnerInvitation(ctx, identity.ScopeProvider, id, "")
	if err != nil {
		return err
	}
	if s.mailer == nil {
		return apperror.New(apperror.CodeUnavailable, "invitation mailer is not configured")
	}
	res, err := s.provisioner.RegenerateInvitationToken(ctx, inv.ID, s.nowUTC())
	if err != nil {
		return err
	}
	if sendErr := s.mailer.SendOwnerInvitation(ctx, port.OwnerInvitationEmail{
		To:        inv.Email,
		OrgName:   prov.Name,
		ScopeType: identity.ScopeProvider,
		Token:     res.RawToken,
		ExpiresAt: res.ExpiresAt,
	}); sendErr != nil {
		if markErr := s.provisioner.MarkInvitationFailed(ctx, inv.ID, sendErr.Error(), s.nowUTC()); markErr != nil {
			slog.WarnContext(ctx, "mark provider owner invitation failed", "invitationId", inv.ID, "error", markErr)
		}
		return apperror.Wrap(apperror.New(apperror.CodeUnavailable, "failed to send owner invitation email"), sendErr)
	}
	return s.provisioner.MarkInvitationSent(ctx, inv.ID, s.nowUTC())
}

func (s *Service) enrichOne(ctx context.Context, prov *domainprovider.Provider) error {
	if s.metrics == nil {
		return nil
	}
	stats, err := s.metrics.GetProviderStats(ctx, []string{prov.ID})
	if err != nil {
		return err
	}
	if st, ok := stats[prov.ID]; ok {
		prov.Stats = st
	}
	return nil
}

func (s *Service) enrichSlice(ctx context.Context, items []domainprovider.Provider) error {
	if len(items) == 0 || s.metrics == nil {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	stats, err := s.metrics.GetProviderStats(ctx, ids)
	if err != nil {
		return err
	}
	for i := range items {
		if st, ok := stats[items[i].ID]; ok {
			items[i].Stats = st
		}
	}
	return nil
}

func validateListFilter(filter domainprovider.ListFilter) error {
	if filter.Status != "" && filter.Status != domainprovider.StatusActive && filter.Status != domainprovider.StatusLocked {
		return apperror.Invalid("status", "status must be active or locked")
	}
	if filter.LicenseState != "" {
		switch filter.LicenseState {
		case domainprovider.LicenseNone, domainprovider.LicenseValid, domainprovider.LicenseExpiring, domainprovider.LicenseGrace, domainprovider.LicenseExpired:
		default:
			return apperror.Invalid("licenseState", "invalid licenseState")
		}
	}
	switch filter.SortBy {
	case "", "name", "status", "createdAt":
	default:
		return apperror.Invalid("sortBy", "sortBy must be one of name, status, createdAt")
	}
	switch filter.SortOrder {
	case "", "asc", "desc":
	default:
		return apperror.Invalid("sortOrder", "sortOrder must be asc or desc")
	}
	if filter.CreatedFrom != nil && filter.CreatedTo != nil && filter.CreatedFrom.After(*filter.CreatedTo) {
		return apperror.Invalid("createdFrom", "createdFrom must not be after createdTo")
	}
	return nil
}
