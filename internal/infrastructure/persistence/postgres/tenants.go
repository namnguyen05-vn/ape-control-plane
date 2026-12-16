package postgres

import (
	"context"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/tenant"
)

// TenantRepository is the PostgreSQL implementation of port.TenantRepository.
type TenantRepository struct {
	db querier
}

var _ port.TenantRepository = (*TenantRepository)(nil)

// NewTenantRepository creates a TenantRepository.
func NewTenantRepository(db querier) *TenantRepository {
	return &TenantRepository{db: db}
}

// ListPlans returns all permission plans ordered by sort_order.
func (r *TenantRepository) ListPlans(ctx context.Context) ([]tenant.PermissionPlan, error) {
	// TODO(member-2): SELECT code, name, description, sort_order, created_at FROM permission_plans ORDER BY sort_order ASC.
	return nil, apperror.New(apperror.CodeUnavailable, "tenant repository ListPlans is not implemented yet")
}

// ListByProvider returns a paginated, filtered page of non-deleted tenants for providerID.
func (r *TenantRepository) ListByProvider(ctx context.Context, providerID string, filter tenant.ListFilter, page port.PageRequest) (port.Page[tenant.Tenant], error) {
	// TODO(member-2): query tenants WHERE provider_id = $1 AND deleted_at IS NULL with parameterized filters & whitelisted sort.
	return port.Page[tenant.Tenant]{}, apperror.New(apperror.CodeUnavailable, "tenant repository ListByProvider is not implemented yet")
}

// GetByID fetches a non-deleted tenant scoped to providerID.
func (r *TenantRepository) GetByID(ctx context.Context, providerID, tenantID string) (tenant.Tenant, error) {
	// TODO(member-2): query tenant WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL, map pgx.ErrNoRows to tenant.ErrNotFound.
	return tenant.Tenant{}, apperror.New(apperror.CodeUnavailable, "tenant repository GetByID is not implemented yet")
}

// Create inserts a new tenant row using querierFromContext(ctx, r.db).
func (r *TenantRepository) Create(ctx context.Context, t tenant.Tenant) error {
	// TODO(member-2): INSERT INTO tenants using querierFromContext(ctx, r.db); map uq_tenants_provider_code to tenant.ErrCodeAlreadyExists.
	return apperror.New(apperror.CodeUnavailable, "tenant repository Create is not implemented yet")
}

// Update updates mutable fields of a non-deleted tenant.
func (r *TenantRepository) Update(ctx context.Context, t tenant.Tenant) error {
	// TODO(member-2): UPDATE tenants SET name, plan_code, contact_*, description, updated_at WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "tenant repository Update is not implemented yet")
}

// UpdateStatus persists lock/unlock status transitions for a non-deleted tenant.
func (r *TenantRepository) UpdateStatus(ctx context.Context, t tenant.Tenant) error {
	// TODO(member-2): UPDATE tenants SET status, locked_at, locked_by, updated_at WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "tenant repository UpdateStatus is not implemented yet")
}

// SoftDelete marks a non-deleted tenant as deleted.
func (r *TenantRepository) SoftDelete(ctx context.Context, providerID, tenantID, deletedBy string, deletedAt time.Time) error {
	// TODO(member-3): UPDATE tenants SET deleted_at, deleted_by, updated_at WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "tenant repository SoftDelete is not implemented yet")
}
