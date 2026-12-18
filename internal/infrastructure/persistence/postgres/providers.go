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
	"ape-control-plane/internal/domain/provider"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
	orderClause, err := resolveProviderSort(filter.SortBy, filter.SortOrder)
	if err != nil {
		return port.Page[provider.Provider]{}, err
	}

	page = page.Normalize()
	q := querierFromContext(ctx, r.db)

	if filter.LicenseState != "" && filter.LicenseState != provider.LicenseNone {
		hasLicenses, err := tableExists(ctx, q, "licenses")
		if err != nil {
			return port.Page[provider.Provider]{}, fmt.Errorf("check licenses table: %w", err)
		}
		if !hasLicenses {
			return port.Page[provider.Provider]{
				Items:       []provider.Provider{},
				Total:       0,
				PageRequest: page,
			}, nil
		}
	}

	whereSQL, args := buildProviderWhereClause(filter)

	var countBuilder strings.Builder
	countBuilder.WriteString("SELECT COUNT(*) FROM providers WHERE ")
	countBuilder.WriteString(whereSQL)

	var total int
	if err := q.QueryRow(ctx, countBuilder.String(), args...).Scan(&total); err != nil {
		return port.Page[provider.Provider]{}, fmt.Errorf("count providers: %w", err)
	}

	limitPlaceholder := "$" + strconv.Itoa(len(args)+1)
	offsetPlaceholder := "$" + strconv.Itoa(len(args)+2)

	var listBuilder strings.Builder
	listBuilder.WriteString("SELECT id::text, code, name, status, is_internal, owner_email, ")
	listBuilder.WriteString("owner_user_id::text, contact_name, contact_email, contact_phone, ")
	listBuilder.WriteString("address, description, locked_at, locked_by::text, created_at, updated_at ")
	listBuilder.WriteString("FROM providers WHERE ")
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
		return port.Page[provider.Provider]{}, fmt.Errorf("list providers: %w", err)
	}
	defer rows.Close()

	items := make([]provider.Provider, 0)
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return port.Page[provider.Provider]{}, fmt.Errorf("scan provider: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return port.Page[provider.Provider]{}, fmt.Errorf("iterate providers: %w", err)
	}

	return port.Page[provider.Provider]{
		Items:       items,
		Total:       total,
		PageRequest: page,
	}, nil
}

// GetByID fetches a non-deleted provider by ID.
func (r *ProviderRepository) GetByID(ctx context.Context, id string) (provider.Provider, error) {
	return r.lookup(ctx, querierFromContext(ctx, r.db), id, false)
}

// GetByIDForUpdate serializes provider changes with tenant writes until commit.
func (r *ProviderRepository) GetByIDForUpdate(ctx context.Context, id string) (provider.Provider, error) {
	tx, ok := ctx.Value(txContextKey{}).(pgx.Tx)
	if !ok {
		return provider.Provider{}, fmt.Errorf("provider row lock requires a transaction")
	}
	return r.lookup(ctx, tx, id, true)
}

func (r *ProviderRepository) lookup(ctx context.Context, q querier, id string, forUpdate bool) (provider.Provider, error) {
	if _, err := uuid.Parse(id); err != nil {
		return provider.Provider{}, provider.ErrNotFound
	}

	query := `SELECT id::text, code, name, status, is_internal, owner_email,
		        owner_user_id::text, contact_name, contact_email, contact_phone,
		        address, description, locked_at, locked_by::text, created_at, updated_at
		 FROM providers
		 WHERE id = $1 AND NOT is_delete`
	if forUpdate {
		query += " FOR UPDATE"
	}
	row := q.QueryRow(ctx, query, id)
	p, err := scanProvider(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return provider.Provider{}, provider.ErrNotFound
		}
		return provider.Provider{}, fmt.Errorf("get provider: %w", err)
	}
	return p, nil
}

// Create inserts a new provider row using querierFromContext(ctx, r.db).
func (r *ProviderRepository) Create(ctx context.Context, p provider.Provider) error {
	if _, err := uuid.Parse(p.ID); err != nil {
		return apperror.Invalid("id", "provider id must be a valid UUID")
	}

	q := querierFromContext(ctx, r.db)
	_, err := q.Exec(ctx,
		`INSERT INTO providers (
			id, code, name, status, is_internal, owner_email, owner_user_id,
			contact_name, contact_email, contact_phone, address, description, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		p.ID,
		p.Code,
		p.Name,
		string(p.Status),
		p.IsInternal,
		p.OwnerEmail,
		nullableUUID(p.OwnerUserID),
		p.Contact.Name,
		p.Contact.Email,
		p.Contact.Phone,
		p.Address,
		p.Description,
		p.CreatedAt,
		p.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err, "uq_providers_code") {
			return provider.ErrCodeAlreadyExists
		}
		return fmt.Errorf("insert provider: %w", err)
	}
	return nil
}

// SetOwnerUserID binds the provisioned first owner account to a newly created provider.
func (r *ProviderRepository) SetOwnerUserID(ctx context.Context, providerID, ownerUserID string) error {
	if _, err := uuid.Parse(providerID); err != nil {
		return provider.ErrNotFound
	}
	if _, err := uuid.Parse(ownerUserID); err != nil {
		return apperror.Invalid("ownerUserId", "ownerUserId must be a valid UUID")
	}

	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx,
		`UPDATE providers
		 SET owner_user_id = $2
		 WHERE id = $1 AND deleted_at IS NULL`,
		providerID, ownerUserID,
	)
	if err != nil {
		return fmt.Errorf("set provider owner user id: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return provider.ErrNotFound
	}
	return nil
}

// Update updates mutable fields of a non-deleted provider.
func (r *ProviderRepository) Update(ctx context.Context, p provider.Provider) error {
	if _, err := uuid.Parse(p.ID); err != nil {
		return provider.ErrNotFound
	}

	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx,
		`UPDATE providers
		 SET name = $2, contact_name = $3, contact_email = $4, contact_phone = $5,
		     address = $6, description = $7, updated_at = $8
		 WHERE id = $1 AND deleted_at IS NULL`,
		p.ID,
		p.Name,
		p.Contact.Name,
		p.Contact.Email,
		p.Contact.Phone,
		p.Address,
		p.Description,
		p.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update provider: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return provider.ErrNotFound
	}
	return nil
}

// UpdateStatus updates the provider and all live tenants in one SQL statement.
// Count the provider row even if it has no tenants or they already match.
func (r *ProviderRepository) UpdateStatus(ctx context.Context, p provider.Provider) error {
	if _, err := uuid.Parse(p.ID); err != nil {
		return provider.ErrNotFound
	}
	q := querierFromContext(ctx, r.db)
	var changed bool
	err := q.QueryRow(ctx, `
		WITH parent AS (
			UPDATE providers SET status = $2, locked_at = $3, locked_by = $4, updated_at = $5
			WHERE id = $1 AND NOT is_internal AND NOT is_delete
			RETURNING id, status, locked_at, locked_by, updated_at
		), children AS (
			UPDATE tenants t
			SET status = p.status, locked_at = p.locked_at, locked_by = p.locked_by, updated_at = p.updated_at
			FROM parent p
			WHERE t.provider_id = p.id AND t.deleted_at IS NULL AND t.status <> p.status
		)
		SELECT EXISTS (SELECT FROM parent)`,
		p.ID, string(p.Status), p.LockedAt, nullableUUID(p.LockedBy), p.UpdatedAt,
	).Scan(&changed)
	if err != nil {
		return fmt.Errorf("update provider and tenant statuses: %w", err)
	}
	if !changed {
		return provider.ErrNotFound
	}
	return nil
}

// SoftDelete runs with the parent row locked by the service.
func (r *ProviderRepository) SoftDelete(ctx context.Context, id, deletedBy string, deletedAt time.Time) error {
	if _, err := uuid.Parse(id); err != nil {
		return provider.ErrNotFound
	}
	q := querierFromContext(ctx, r.db)
	tag, err := q.Exec(ctx, `
		UPDATE providers p SET deleted_at = $3, deleted_by = $2, updated_at = $3
		WHERE p.id = $1 AND NOT p.is_internal AND NOT p.is_delete
		  AND NOT EXISTS (SELECT FROM tenants WHERE provider_id = p.id AND deleted_at IS NULL)`,
		id, deletedBy, deletedAt)
	if err != nil {
		return fmt.Errorf("soft delete provider: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return provider.ErrHasDependencies
	}
	return nil
}

func scanProvider(row pgx.Row) (provider.Provider, error) {
	var (
		p           provider.Provider
		statusStr   string
		ownerUserID *string
		lockedBy    *string
	)
	err := row.Scan(
		&p.ID,
		&p.Code,
		&p.Name,
		&statusStr,
		&p.IsInternal,
		&p.OwnerEmail,
		&ownerUserID,
		&p.Contact.Name,
		&p.Contact.Email,
		&p.Contact.Phone,
		&p.Address,
		&p.Description,
		&p.LockedAt,
		&lockedBy,
		&p.CreatedAt,
		&p.UpdatedAt,
	)
	if err != nil {
		return provider.Provider{}, err
	}
	p.Status = provider.Status(statusStr)
	if ownerUserID != nil {
		p.OwnerUserID = *ownerUserID
	}
	if lockedBy != nil {
		p.LockedBy = *lockedBy
	}
	return p, nil
}

func buildProviderWhereClause(filter provider.ListFilter) (string, []any) {
	clauses := []string{"deleted_at IS NULL"}
	args := make([]any, 0, 4)

	if search := strings.TrimSpace(filter.Search); search != "" {
		args = append(args, "%"+escapeLike(search)+"%")
		p := "$" + strconv.Itoa(len(args))
		clauses = append(clauses, "(name ILIKE "+p+" ESCAPE '\\' OR code ILIKE "+p+" ESCAPE '\\' OR owner_email ILIKE "+p+" ESCAPE '\\')")
	}
	if filter.Status != "" {
		args = append(args, string(filter.Status))
		clauses = append(clauses, "status = $"+strconv.Itoa(len(args)))
	}
	if filter.CreatedFrom != nil {
		args = append(args, filter.CreatedFrom.UTC())
		clauses = append(clauses, "created_at >= $"+strconv.Itoa(len(args)))
	}
	if filter.CreatedTo != nil {
		args = append(args, filter.CreatedTo.UTC())
		clauses = append(clauses, "created_at <= $"+strconv.Itoa(len(args)))
	}

	return strings.Join(clauses, " AND "), args
}

func resolveProviderSort(sortBy, sortOrder string) (string, error) {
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
	default:
		return "", apperror.Invalid("sortBy", "sortBy must be one of name, status, createdAt")
	}
}
