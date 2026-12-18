package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/tenant"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	q := querierFromContext(ctx, r.db)
	rows, err := q.Query(ctx,
		`SELECT code, name, description, sort_order, created_at
		 FROM permission_plans
		 ORDER BY sort_order ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list permission plans: %w", err)
	}
	defer rows.Close()

	plans := make([]tenant.PermissionPlan, 0, 3)
	for rows.Next() {
		var code string
		var plan tenant.PermissionPlan
		if err := rows.Scan(&code, &plan.Name, &plan.Description, &plan.SortOrder, &plan.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan permission plan: %w", err)
		}
		plan.Code = tenant.PlanCode(code)
		plans = append(plans, plan)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate permission plans: %w", err)
	}
	return plans, nil
}

// Read the inherited lock without modifying the tenant's own status or lock metadata.
const tenantEffectiveStatus = `CASE WHEN p.status = 'locked' THEN 'locked' ELSE t.status END`
const tenantReadColumns = `t.id::text AS id, t.provider_id::text, t.code, t.name, ` + tenantEffectiveStatus + ` AS status,
	t.plan_code, t.owner_email, t.owner_user_id::text, t.contact_name, t.contact_email, t.contact_phone, t.description,
	CASE WHEN t.status = 'locked' THEN t.locked_at ELSE p.locked_at END,
	(CASE WHEN t.status = 'locked' THEN t.locked_by ELSE p.locked_by END)::text, t.created_at, t.updated_at`
const tenantReadFrom = ` FROM tenants t JOIN providers p ON p.id = t.provider_id WHERE `

// ListByProvider returns a paginated, filtered page of non-deleted tenants for providerID.
func (r *TenantRepository) ListByProvider(ctx context.Context, providerID string, filter tenant.ListFilter, page port.PageRequest) (port.Page[tenant.Tenant], error) {
	if _, err := uuid.Parse(providerID); err != nil {
		return port.Page[tenant.Tenant]{}, apperror.Invalid("providerId", "providerId must be a valid UUID")
	}
	orderClause, err := resolveTenantSort(filter.SortBy, filter.SortOrder)
	if err != nil {
		return port.Page[tenant.Tenant]{}, err
	}

	page = page.Normalize()
	q := querierFromContext(ctx, r.db)

	whereSQL, args := buildTenantWhereClause(providerID, filter)

	var countBuilder strings.Builder
	countBuilder.WriteString("SELECT COUNT(*)" + tenantReadFrom)
	countBuilder.WriteString(whereSQL)

	var total int
	if err := q.QueryRow(ctx, countBuilder.String(), args...).Scan(&total); err != nil {
		return port.Page[tenant.Tenant]{}, fmt.Errorf("count tenants: %w", err)
	}

	limitPlaceholder := "$" + strconv.Itoa(len(args)+1)
	offsetPlaceholder := "$" + strconv.Itoa(len(args)+2)

	var listBuilder strings.Builder
	listBuilder.WriteString("SELECT " + tenantReadColumns + tenantReadFrom)
	listBuilder.WriteString(whereSQL)
	listBuilder.WriteByte(' ')
	listBuilder.WriteString(orderClause)
	listBuilder.WriteString(" LIMIT ")
	listBuilder.WriteString(limitPlaceholder)
	listBuilder.WriteString(" OFFSET ")
	listBuilder.WriteString(offsetPlaceholder)

	listArgs := append(args, page.Limit, page.Offset)

	rows, err := q.Query(ctx, listBuilder.String(), listArgs...)
	if err != nil {
		return port.Page[tenant.Tenant]{}, fmt.Errorf("list tenants: %w", err)
	}
	defer rows.Close()

	items := make([]tenant.Tenant, 0)
	for rows.Next() {
		t, err := scanTenant(rows)
		if err != nil {
			return port.Page[tenant.Tenant]{}, fmt.Errorf("scan tenant: %w", err)
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return port.Page[tenant.Tenant]{}, fmt.Errorf("iterate tenants: %w", err)
	}

	return port.Page[tenant.Tenant]{
		Items:       items,
		Total:       total,
		PageRequest: page,
	}, nil
}

// GetByID fetches a non-deleted tenant scoped to providerID.
func (r *TenantRepository) GetByID(ctx context.Context, providerID, tenantID string) (tenant.Tenant, error) {
	if _, err := uuid.Parse(providerID); err != nil {
		return tenant.Tenant{}, tenant.ErrNotFound
	}
	if _, err := uuid.Parse(tenantID); err != nil {
		return tenant.Tenant{}, tenant.ErrNotFound
	}

	q := querierFromContext(ctx, r.db)
	row := q.QueryRow(ctx,
		"SELECT "+tenantReadColumns+tenantReadFrom+"t.id = $1 AND t.provider_id = $2 AND t.deleted_at IS NULL",
		tenantID, providerID,
	)
	t, err := scanTenant(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return tenant.Tenant{}, tenant.ErrNotFound
		}
		return tenant.Tenant{}, fmt.Errorf("get tenant: %w", err)
	}
	return t, nil
}

// Create inserts a new tenant row using querierFromContext(ctx, r.db).
func (r *TenantRepository) Create(ctx context.Context, t tenant.Tenant) error {
	if _, err := uuid.Parse(t.ID); err != nil {
		return apperror.Invalid("id", "tenant id must be a valid UUID")
	}
	if _, err := uuid.Parse(t.ProviderID); err != nil {
		return tenant.ErrProviderNotFound
	}

	q := querierFromContext(ctx, r.db)
	_, err := q.Exec(ctx,
		`INSERT INTO tenants (
			id, provider_id, code, name, status, plan_code, owner_email, owner_user_id,
			contact_name, contact_email, contact_phone, description, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		t.ID,
		t.ProviderID,
		t.Code,
		t.Name,
		string(t.Status),
		string(t.PlanCode),
		t.OwnerEmail,
		nullableUUID(t.OwnerUserID),
		t.Contact.Name,
		t.Contact.Email,
		t.Contact.Phone,
		t.Description,
		t.CreatedAt,
		t.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err, "uq_tenants_provider_code") {
			return tenant.ErrCodeAlreadyExists
		}
		if isForeignKeyViolation(err, "tenants_provider_id_fkey") {
			return tenant.ErrProviderNotFound
		}
		if isForeignKeyViolation(err, "tenants_plan_code_fkey") {
			return tenant.ErrPlanInvalid
		}
		return fmt.Errorf("insert tenant: %w", err)
	}
	return nil
}

// SetOwnerUserID binds the provisioned first owner account to a newly created tenant.
func (r *TenantRepository) SetOwnerUserID(ctx context.Context, providerID, tenantID, ownerUserID string) error {
	if _, err := uuid.Parse(providerID); err != nil {
		return tenant.ErrNotFound
	}
	if _, err := uuid.Parse(tenantID); err != nil {
		return tenant.ErrNotFound
	}
	if _, err := uuid.Parse(ownerUserID); err != nil {
		return apperror.Invalid("ownerUserId", "ownerUserId must be a valid UUID")
	}

	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx,
		`UPDATE tenants
		 SET owner_user_id = $3, updated_at = NOW()
		 WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL`,
		tenantID, providerID, ownerUserID,
	)
	if err != nil {
		return fmt.Errorf("set tenant owner user id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

// Update updates mutable fields of a non-deleted tenant.
func (r *TenantRepository) Update(ctx context.Context, t tenant.Tenant) error {
	if _, err := uuid.Parse(t.ID); err != nil {
		return tenant.ErrNotFound
	}
	if _, err := uuid.Parse(t.ProviderID); err != nil {
		return tenant.ErrNotFound
	}

	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx,
		`UPDATE tenants
		 SET name = $3, plan_code = $4, contact_name = $5, contact_email = $6,
		     contact_phone = $7, description = $8, updated_at = $9
		 WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL`,
		t.ID,
		t.ProviderID,
		t.Name,
		string(t.PlanCode),
		t.Contact.Name,
		t.Contact.Email,
		t.Contact.Phone,
		t.Description,
		t.UpdatedAt,
	)
	if err != nil {
		if isForeignKeyViolation(err, "tenants_plan_code_fkey") {
			return tenant.ErrPlanInvalid
		}
		return fmt.Errorf("update tenant: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

// UpdateStatus persists lock/unlock status transitions for a non-deleted tenant.
func (r *TenantRepository) UpdateStatus(ctx context.Context, t tenant.Tenant) error {
	if _, err := uuid.Parse(t.ID); err != nil {
		return tenant.ErrNotFound
	}
	if _, err := uuid.Parse(t.ProviderID); err != nil {
		return tenant.ErrNotFound
	}

	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx,
		`UPDATE tenants
		 SET status = $3, locked_at = $4, locked_by = $5, updated_at = $6
		 WHERE id = $1 AND provider_id = $2 AND deleted_at IS NULL`,
		t.ID,
		t.ProviderID,
		string(t.Status),
		t.LockedAt,
		nullableUUID(t.LockedBy),
		t.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update tenant status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

// SoftDelete marks a non-deleted tenant as deleted.
func (r *TenantRepository) SoftDelete(ctx context.Context, providerID, tenantID, deletedBy string, deletedAt time.Time) error {
	if _, err := uuid.Parse(providerID); err != nil {
		return tenant.ErrNotFound
	}
	if _, err := uuid.Parse(tenantID); err != nil {
		return tenant.ErrNotFound
	}
	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx, `
		UPDATE tenants SET deleted_at = $4, deleted_by = $3, updated_at = $4
		WHERE provider_id = $1 AND id = $2 AND NOT is_delete`,
		providerID, tenantID, deletedBy, deletedAt)
	if err != nil {
		return fmt.Errorf("soft delete tenant: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return tenant.ErrNotFound
	}
	return nil
}

func scanTenant(row pgx.Row) (tenant.Tenant, error) {
	var (
		t           tenant.Tenant
		statusStr   string
		planCodeStr string
		ownerUserID *string
		lockedBy    *string
	)
	err := row.Scan(
		&t.ID,
		&t.ProviderID,
		&t.Code,
		&t.Name,
		&statusStr,
		&planCodeStr,
		&t.OwnerEmail,
		&ownerUserID,
		&t.Contact.Name,
		&t.Contact.Email,
		&t.Contact.Phone,
		&t.Description,
		&t.LockedAt,
		&lockedBy,
		&t.CreatedAt,
		&t.UpdatedAt,
	)
	if err != nil {
		return tenant.Tenant{}, err
	}
	t.Status = tenant.Status(statusStr)
	t.PlanCode = tenant.PlanCode(planCodeStr)
	if ownerUserID != nil {
		t.OwnerUserID = *ownerUserID
	}
	if lockedBy != nil {
		t.LockedBy = *lockedBy
	}
	return t, nil
}

func buildTenantWhereClause(providerID string, filter tenant.ListFilter) (string, []any) {
	var clauses []string
	args := make([]any, 0, 6)

	args = append(args, providerID)
	clauses = append(clauses, "t.provider_id = $1", "t.deleted_at IS NULL")

	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+escapeLike(search)+"%")
		p := "$" + strconv.Itoa(len(args))
		clauses = append(clauses, "(t.name ILIKE "+p+" ESCAPE '\\' OR t.code ILIKE "+p+" ESCAPE '\\' OR t.owner_email ILIKE "+p+" ESCAPE '\\')")
	}
	if filter.Status != "" {
		args = append(args, string(filter.Status))
		clauses = append(clauses, tenantEffectiveStatus+" = $"+strconv.Itoa(len(args)))
	}
	if filter.PlanCode != "" {
		args = append(args, string(filter.PlanCode))
		clauses = append(clauses, "t.plan_code = $"+strconv.Itoa(len(args)))
	}
	if filter.CreatedFrom != nil {
		args = append(args, filter.CreatedFrom.UTC())
		clauses = append(clauses, "t.created_at >= $"+strconv.Itoa(len(args)))
	}
	if filter.CreatedTo != nil {
		args = append(args, filter.CreatedTo.UTC())
		clauses = append(clauses, "t.created_at <= $"+strconv.Itoa(len(args)))
	}

	return strings.Join(clauses, " AND "), args
}

func resolveTenantSort(sortBy, sortOrder string) (string, error) {
	order := strings.ToLower(strings.TrimSpace(sortOrder))
	switch order {
	case "":
		if sortBy == "" {
			order = "desc"
		} else {
			order = "asc"
		}
	case "asc", "desc":
	default:
		return "", apperror.Invalid("sortOrder", "sortOrder must be asc or desc")
	}

	switch sortBy {
	case "", "createdAt":
		if order == "asc" {
			return "ORDER BY created_at ASC, id ASC", nil
		}
		return "ORDER BY created_at DESC, id ASC", nil
	case "name":
		if order == "asc" {
			return "ORDER BY name ASC, id ASC", nil
		}
		return "ORDER BY name DESC, id ASC", nil
	case "status":
		if order == "asc" {
			return "ORDER BY status ASC, id ASC", nil
		}
		return "ORDER BY status DESC, id ASC", nil
	case "planCode":
		if order == "asc" {
			return "ORDER BY plan_code ASC, id ASC", nil
		}
		return "ORDER BY plan_code DESC, id ASC", nil
	default:
		return "", apperror.Invalid("sortBy", "sortBy must be one of name, status, planCode, createdAt")
	}
}

func escapeLike(raw string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(raw)
}
