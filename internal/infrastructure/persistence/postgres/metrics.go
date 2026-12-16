package postgres

import (
	"context"
	"fmt"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/provider"
	"ape-control-plane/internal/domain/tenant"
)

// MetricsReader aggregates operational counters for providers and tenants.
type MetricsReader struct {
	db querier
}

var (
	_ port.ProviderMetricsReader = (*MetricsReader)(nil)
	_ port.TenantMetricsReader   = (*MetricsReader)(nil)
)

// NewMetricsReader creates a MetricsReader.
func NewMetricsReader(db querier) *MetricsReader {
	return &MetricsReader{db: db}
}

// GetProviderStats returns aggregated counters keyed by provider ID.
// Fields backed by modules not yet deployed default safely to zero/none.
func (m *MetricsReader) GetProviderStats(ctx context.Context, providerIDs []string) (map[string]provider.Stats, error) {
	out := make(map[string]provider.Stats, len(providerIDs))
	if len(providerIDs) == 0 {
		return out, nil
	}
	for _, id := range providerIDs {
		out[id] = provider.Stats{
			License: provider.LicenseSummary{State: provider.LicenseNone},
		}
	}

	rows, err := m.db.Query(ctx,
		`SELECT provider_id::text, COUNT(*)
		 FROM tenants
		 WHERE deleted_at IS NULL AND provider_id::text = ANY($1)
		 GROUP BY provider_id`,
		providerIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("query provider tenant counts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, fmt.Errorf("scan provider tenant count: %w", err)
		}
		st := out[id]
		st.TenantCount = count
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate provider tenant counts: %w", err)
	}
	return out, nil
}

// GetTenantStats returns aggregated counters keyed by tenant ID.
// Fields backed by modules not yet deployed default safely to zero.
func (m *MetricsReader) GetTenantStats(ctx context.Context, tenantIDs []string) (map[string]tenant.Stats, error) {
	out := make(map[string]tenant.Stats, len(tenantIDs))
	if len(tenantIDs) == 0 {
		return out, nil
	}
	for _, id := range tenantIDs {
		out[id] = tenant.Stats{}
	}

	hasSites, err := tableExists(ctx, m.db, "sites")
	if err != nil {
		return nil, fmt.Errorf("check sites table: %w", err)
	}
	if hasSites {
		rows, err := m.db.Query(ctx,
			`SELECT tenant_id::text, COUNT(*)
			 FROM sites
			 WHERE deleted_at IS NULL AND tenant_id::text = ANY($1)
			 GROUP BY tenant_id`,
			tenantIDs,
		)
		if err != nil {
			return nil, fmt.Errorf("query tenant site counts: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var id string
			var count int
			if err := rows.Scan(&id, &count); err != nil {
				return nil, fmt.Errorf("scan tenant site count: %w", err)
			}
			st := out[id]
			st.SiteCount = count
			out[id] = st
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate tenant site counts: %w", err)
		}
	}
	return out, nil
}
