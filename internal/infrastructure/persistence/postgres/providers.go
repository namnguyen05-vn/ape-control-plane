package postgres

import (
	"context"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/provider"
)

// ProviderRepository is the PostgreSQL implementation of port.ProviderRepository.
type ProviderRepository struct {
	db querier
}

var _ port.ProviderRepository = (*ProviderRepository)(nil)

// NewProviderRepository creates a ProviderRepository.
func NewProviderRepository(db querier) *ProviderRepository {
	return &ProviderRepository{db: db}
}

// List returns a paginated, filtered page of non-deleted providers.
func (r *ProviderRepository) List(ctx context.Context, filter provider.ListFilter, page port.PageRequest) (port.Page[provider.Provider], error) {
	// TODO(member-1): query providers WHERE deleted_at IS NULL with parameterized filters & whitelisted sortBy/sortOrder.
	return port.Page[provider.Provider]{}, apperror.New(apperror.CodeUnavailable, "provider repository List is not implemented yet")
}

// GetByID fetches a non-deleted provider by ID.
func (r *ProviderRepository) GetByID(ctx context.Context, id string) (provider.Provider, error) {
	// TODO(member-1): query provider by id WHERE deleted_at IS NULL, map pgx.ErrNoRows to provider.ErrNotFound.
	return provider.Provider{}, apperror.New(apperror.CodeUnavailable, "provider repository GetByID is not implemented yet")
}

// Create inserts a new provider row using querierFromContext(ctx, r.db).
func (r *ProviderRepository) Create(ctx context.Context, p provider.Provider) error {
	// TODO(member-1): INSERT INTO providers using querierFromContext(ctx, r.db); map uq_providers_code to provider.ErrCodeAlreadyExists.
	return apperror.New(apperror.CodeUnavailable, "provider repository Create is not implemented yet")
}

// Update updates mutable fields of a non-deleted provider.
func (r *ProviderRepository) Update(ctx context.Context, p provider.Provider) error {
	// TODO(member-1): UPDATE providers SET name, contact_*, address, description, updated_at WHERE id = $1 AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "provider repository Update is not implemented yet")
}

// UpdateStatus persists lock/unlock status transitions for a non-deleted provider.
func (r *ProviderRepository) UpdateStatus(ctx context.Context, p provider.Provider) error {
	// TODO(member-1): UPDATE providers SET status, locked_at, locked_by, updated_at WHERE id = $1 AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "provider repository UpdateStatus is not implemented yet")
}

// SoftDelete marks a non-internal, non-deleted provider as deleted.
func (r *ProviderRepository) SoftDelete(ctx context.Context, id, deletedBy string, deletedAt time.Time) error {
	// TODO(member-3): UPDATE providers SET deleted_at, deleted_by, updated_at WHERE id = $1 AND is_internal = FALSE AND deleted_at IS NULL.
	return apperror.New(apperror.CodeUnavailable, "provider repository SoftDelete is not implemented yet")
}
