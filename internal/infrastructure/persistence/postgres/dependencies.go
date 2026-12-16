package postgres

import (
	"context"
	"fmt"

	"ape-control-plane/internal/application/port"
)

// DependencyChecker inspects child tables before soft-deleting a Provider or Tenant.
type DependencyChecker struct {
	db querier
}

var (
	_ port.ProviderDependencyChecker = (*DependencyChecker)(nil)
	_ port.TenantDependencyChecker   = (*DependencyChecker)(nil)
)

// NewDependencyChecker creates a DependencyChecker.
func NewDependencyChecker(db querier) *DependencyChecker {
	return &DependencyChecker{db: db}
}

// CheckProviderDependencies counts active tenants and linked APs for providerID.
func (d *DependencyChecker) CheckProviderDependencies(ctx context.Context, providerID string) (port.ProviderDependencies, error) {
	q := querierFromContext(ctx, d.db)
	var deps port.ProviderDependencies

	if err := q.QueryRow(ctx,
		`SELECT COUNT(*) FROM tenants WHERE provider_id = $1 AND deleted_at IS NULL`,
		providerID,
	).Scan(&deps.Tenants); err != nil {
		return port.ProviderDependencies{}, fmt.Errorf("count provider tenants: %w", err)
	}

	hasDevices, err := tableExists(ctx, q, "devices")
	if err != nil {
		return port.ProviderDependencies{}, fmt.Errorf("check devices table: %w", err)
	}
	if hasDevices {
		if err := q.QueryRow(ctx,
			`SELECT COUNT(*) FROM devices WHERE provider_id = $1 AND deleted_at IS NULL`,
			providerID,
		).Scan(&deps.APs); err != nil {
			return port.ProviderDependencies{}, fmt.Errorf("count provider devices: %w", err)
		}
	}
	return deps, nil
}

// CheckTenantDependencies counts active sites and linked APs for tenantID.
func (d *DependencyChecker) CheckTenantDependencies(ctx context.Context, providerID, tenantID string) (port.TenantDependencies, error) {
	q := querierFromContext(ctx, d.db)
	var deps port.TenantDependencies

	hasSites, err := tableExists(ctx, q, "sites")
	if err != nil {
		return port.TenantDependencies{}, fmt.Errorf("check sites table: %w", err)
	}
	if hasSites {
		if err := q.QueryRow(ctx,
			`SELECT COUNT(*) FROM sites WHERE tenant_id = $1 AND deleted_at IS NULL`,
			tenantID,
		).Scan(&deps.Sites); err != nil {
			return port.TenantDependencies{}, fmt.Errorf("count tenant sites: %w", err)
		}
	}

	hasDevices, err := tableExists(ctx, q, "devices")
	if err != nil {
		return port.TenantDependencies{}, fmt.Errorf("check devices table: %w", err)
	}
	if hasDevices {
		if err := q.QueryRow(ctx,
			`SELECT COUNT(*) FROM devices WHERE provider_id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
			providerID, tenantID,
		).Scan(&deps.APs); err != nil {
			return port.TenantDependencies{}, fmt.Errorf("count tenant devices: %w", err)
		}
	}
	return deps, nil
}
