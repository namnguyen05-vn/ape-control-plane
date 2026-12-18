// Package tenant implements the Tenant and Permission Plan use cases.
package tenant

import (
	"context"
	"errors"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	domainprovider "ape-control-plane/internal/domain/provider"
	domaintenant "ape-control-plane/internal/domain/tenant"
)

// Service orchestrates Tenant use cases across persistence, provisioning, and notification ports.
type Service struct {
	tx          port.Transactor
	providers   port.ProviderReader
	tenants     port.TenantRepository
	metrics     port.TenantMetricsReader
	deps        port.TenantDependencyChecker
	provisioner port.UserProvisioner
	passwords   port.PasswordVerifier
	mailer      port.InvitationMailer
	now         func() time.Time
}

// NewService constructs a Tenant Service with all required ports.
func NewService(
	tx port.Transactor,
	providers port.ProviderReader,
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
		now:         time.Now,
	}
}

func (s *Service) nowUTC() time.Time {
	if s.now == nil {
		return time.Now().UTC()
	}
	return s.now().UTC()
}

// ListPlans returns all built-in tenant permission plans.
func (s *Service) ListPlans(ctx context.Context, p identity.Principal) ([]domaintenant.PermissionPlan, error) {
	if p.IsTenantScoped() {
		return nil, identity.ErrPermissionDenied
	}
	if err := p.Require(identity.PermPlansRead); err != nil {
		return nil, err
	}
	return s.tenants.ListPlans(ctx)
}

// List returns a paginated, filtered list of tenants within a provider.
func (s *Service) List(ctx context.Context, p identity.Principal, providerID string, filter domaintenant.ListFilter, page port.PageRequest) (port.Page[domaintenant.Tenant], error) {
	if err := p.Require(identity.PermTenantsRead); err != nil {
		return port.Page[domaintenant.Tenant]{}, err
	}
	if err := p.RequireProvider(providerID); err != nil {
		return port.Page[domaintenant.Tenant]{}, err
	}
	if err := validateListFilter(filter); err != nil {
		return port.Page[domaintenant.Tenant]{}, err
	}
	page = page.Normalize()
	result, err := s.tenants.ListByProvider(ctx, providerID, filter, page)
	if err != nil {
		return port.Page[domaintenant.Tenant]{}, err
	}
	if err := s.enrichSlice(ctx, result.Items); err != nil {
		return port.Page[domaintenant.Tenant]{}, err
	}
	return result, nil
}

// Get returns a single tenant within a provider, enriched with stats.
func (s *Service) Get(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error) {
	if err := p.Require(identity.PermTenantsRead); err != nil {
		return domaintenant.Tenant{}, err
	}
	if err := p.RequireProvider(providerID); err != nil {
		return domaintenant.Tenant{}, err
	}
	ten, err := s.tenants.GetByID(ctx, providerID, tenantID)
	if err != nil {
		return domaintenant.Tenant{}, err
	}
	if err := s.enrichOne(ctx, &ten); err != nil {
		return domaintenant.Tenant{}, err
	}
	return ten, nil
}

// Create creates a tenant under an active provider and provisions its first owner account atomically.
func (s *Service) Create(ctx context.Context, p identity.Principal, providerID string, in domaintenant.CreateInput) (domaintenant.Tenant, error) {
	if err := p.Require(identity.PermTenantsWrite); err != nil {
		return domaintenant.Tenant{}, err
	}
	if err := p.RequireProvider(providerID); err != nil {
		return domaintenant.Tenant{}, err
	}
	now := s.nowUTC()
	ten, err := domaintenant.NewTenant(providerID, in, now)
	if err != nil {
		return domaintenant.Tenant{}, err
	}

	var provRes port.OwnerProvisionResult
	err = s.withActiveProvider(ctx, providerID, func(txCtx context.Context) error {
		if err := s.tenants.Create(txCtx, ten); err != nil {
			return err
		}
		res, err := s.provisioner.ProvisionOwner(txCtx, port.OwnerProvisionRequest{
			Email:      ten.OwnerEmail,
			ScopeType:  identity.ScopeTenant,
			ProviderID: providerID,
			TenantID:   ten.ID,
		}, now)
		if err != nil {
			return err
		}
		if err := s.tenants.SetOwnerUserID(txCtx, providerID, ten.ID, res.UserID); err != nil {
			return err
		}
		ten.OwnerUserID = res.UserID
		provRes = res
		return nil
	})
	if err != nil {
		return domaintenant.Tenant{}, err
	}

	if s.mailer != nil {
		sendErr := s.mailer.SendOwnerInvitation(ctx, port.OwnerInvitationEmail{
			To:        ten.OwnerEmail,
			OrgName:   ten.Name,
			ScopeType: identity.ScopeTenant,
			Token:     provRes.RawToken,
			ExpiresAt: provRes.ExpiresAt,
		})
		if sendErr != nil {
			_ = s.provisioner.MarkInvitationFailed(ctx, provRes.InvitationID, sendErr.Error(), s.nowUTC())
		} else {
			_ = s.provisioner.MarkInvitationSent(ctx, provRes.InvitationID, s.nowUTC())
		}
	}
	return ten, nil
}

// Update changes tenant details without moving it to another provider.
func (s *Service) Update(ctx context.Context, p identity.Principal, providerID, tenantID string, in domaintenant.UpdateInput) (domaintenant.Tenant, error) {
	if err := p.Require(identity.PermTenantsWrite); err != nil {
		return domaintenant.Tenant{}, err
	}
	return s.changeTenant(ctx, p, providerID, tenantID, func(ten *domaintenant.Tenant) error {
		return ten.Update(in, s.nowUTC())
	}, s.tenants.Update)
}

// Delete soft-deletes a tenant after checking its parent and linked resources.
func (s *Service) Delete(ctx context.Context, p identity.Principal, providerID, tenantID, password string) error {
	if err := p.Require(identity.PermTenantsDelete); err != nil {
		return err
	}
	if err := p.RequireProvider(providerID); err != nil {
		return err
	}
	if password == "" {
		return domaintenant.ErrPasswordRequired
	}
	if err := s.passwords.VerifyPassword(ctx, p.UserID, password); err != nil {
		return err
	}
	return s.withActiveProvider(ctx, providerID, func(txCtx context.Context) error {
		ten, err := s.tenants.GetByID(txCtx, providerID, tenantID)
		if err != nil {
			return err
		}
		if err := ten.MarkDeleted(p.UserID, s.nowUTC()); err != nil {
			return err
		}
		deps, err := s.deps.CheckTenantDependencies(txCtx, providerID, tenantID)
		if err != nil {
			return err
		}
		if deps.HasAny() {
			return domaintenant.ErrHasDependencies
		}
		return s.tenants.SoftDelete(txCtx, providerID, tenantID, p.UserID, *ten.DeletedAt)
	})
}

// Lock locks only the selected tenant after exact name confirmation.
func (s *Service) Lock(ctx context.Context, p identity.Principal, providerID, tenantID, confirmName string) (domaintenant.Tenant, error) {
	if err := p.Require(identity.PermTenantsLock); err != nil {
		return domaintenant.Tenant{}, err
	}
	return s.changeTenant(ctx, p, providerID, tenantID, func(ten *domaintenant.Tenant) error {
		return ten.Lock(p.UserID, confirmName, s.nowUTC())
	}, s.tenants.UpdateStatus)
}

// Unlock restores a tenant only while its provider is active.
func (s *Service) Unlock(ctx context.Context, p identity.Principal, providerID, tenantID string) (domaintenant.Tenant, error) {
	if err := p.Require(identity.PermTenantsLock); err != nil {
		return domaintenant.Tenant{}, err
	}
	return s.changeTenant(ctx, p, providerID, tenantID, func(ten *domaintenant.Tenant) error {
		return ten.Unlock(s.nowUTC())
	}, s.tenants.UpdateStatus)
}

// All writes take the parent lock first, including provider lock/unlock and deletion.
func (s *Service) withActiveProvider(ctx context.Context, providerID string, fn func(context.Context) error) error {
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		prov, err := s.providers.GetByIDForUpdate(txCtx, providerID)
		if errors.Is(err, domainprovider.ErrNotFound) {
			return domaintenant.ErrProviderNotFound
		}
		if err != nil {
			return err
		}
		if prov.Status == domainprovider.StatusLocked {
			return domaintenant.ErrProviderLocked
		}
		return fn(txCtx)
	})
}

func (s *Service) changeTenant(ctx context.Context, p identity.Principal, providerID, tenantID string,
	change func(*domaintenant.Tenant) error,
	save func(context.Context, domaintenant.Tenant) error,
) (domaintenant.Tenant, error) {
	if err := p.RequireProvider(providerID); err != nil {
		return domaintenant.Tenant{}, err
	}
	var ten domaintenant.Tenant
	err := s.withActiveProvider(ctx, providerID, func(txCtx context.Context) error {
		var err error
		ten, err = s.tenants.GetByID(txCtx, providerID, tenantID)
		if err != nil {
			return err
		}
		if err := change(&ten); err != nil {
			return err
		}
		return save(txCtx, ten)
	})
	if err != nil {
		return domaintenant.Tenant{}, err
	}
	if err := s.enrichOne(ctx, &ten); err != nil {
		return domaintenant.Tenant{}, err
	}
	return ten, nil
}

// ResendOwnerInvitation retries sending the tenant owner invitation email.
func (s *Service) ResendOwnerInvitation(ctx context.Context, p identity.Principal, providerID, tenantID string) error {
	if err := p.Require(identity.PermTenantsWrite); err != nil {
		return err
	}
	if err := p.RequireProvider(providerID); err != nil {
		return err
	}
	ten, err := s.tenants.GetByID(ctx, providerID, tenantID)
	if err != nil {
		return err
	}
	inv, err := s.provisioner.GetPendingOwnerInvitation(ctx, identity.ScopeTenant, providerID, tenantID)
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
		OrgName:   ten.Name,
		ScopeType: identity.ScopeTenant,
		Token:     res.RawToken,
		ExpiresAt: res.ExpiresAt,
	}); sendErr != nil {
		_ = s.provisioner.MarkInvitationFailed(ctx, inv.ID, sendErr.Error(), s.nowUTC())
		return apperror.Wrap(apperror.New(apperror.CodeUnavailable, "failed to send owner invitation email"), sendErr)
	}
	return s.provisioner.MarkInvitationSent(ctx, inv.ID, s.nowUTC())
}

func (s *Service) enrichOne(ctx context.Context, ten *domaintenant.Tenant) error {
	if s.metrics == nil {
		return nil
	}
	stats, err := s.metrics.GetTenantStats(ctx, []string{ten.ID})
	if err != nil {
		return err
	}
	if st, ok := stats[ten.ID]; ok {
		ten.Stats = st
	}
	return nil
}

func (s *Service) enrichSlice(ctx context.Context, items []domaintenant.Tenant) error {
	if len(items) == 0 || s.metrics == nil {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	stats, err := s.metrics.GetTenantStats(ctx, ids)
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

func validateListFilter(filter domaintenant.ListFilter) error {
	if filter.Status != "" && filter.Status != domaintenant.StatusActive && filter.Status != domaintenant.StatusLocked {
		return apperror.Invalid("status", "status must be active or locked")
	}
	if filter.PlanCode != "" && !filter.PlanCode.IsValid() {
		return domaintenant.ErrPlanInvalid
	}
	switch filter.SortBy {
	case "", "name", "status", "planCode", "createdAt":
	default:
		return apperror.Invalid("sortBy", "sortBy must be one of name, status, planCode, createdAt")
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
