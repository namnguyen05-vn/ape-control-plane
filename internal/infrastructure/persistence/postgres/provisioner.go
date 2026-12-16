package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/identity"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	invitationTokenBytes = 32
	invitationTTL        = 72 * time.Hour
)

// UserProvisioner provisions invited owner accounts, manages invitations, and
// verifies actor passwords for destructive actions.
type UserProvisioner struct {
	db querier
}

var (
	_ port.UserProvisioner  = (*UserProvisioner)(nil)
	_ port.PasswordVerifier = (*UserProvisioner)(nil)
)

// NewUserProvisioner creates a UserProvisioner.
func NewUserProvisioner(db querier) *UserProvisioner {
	return &UserProvisioner{db: db}
}

// ProvisionOwner creates an invited owner user and a pending invitation record.
func (p *UserProvisioner) ProvisionOwner(ctx context.Context, req port.OwnerProvisionRequest, now time.Time) (port.OwnerProvisionResult, error) {
	q := querierFromContext(ctx, p.db)
	userID := uuid.NewString()
	invID := uuid.NewString()
	rawToken, tokenHash, err := generateInviteToken()
	if err != nil {
		return port.OwnerProvisionResult{}, fmt.Errorf("generate invite token: %w", err)
	}
	ts := now.UTC()
	expiresAt := ts.Add(invitationTTL)

	_, err = q.Exec(ctx,
		`INSERT INTO users (
			id, email, full_name, password_hash, scope_type, provider_id, tenant_id,
			role, is_owner, status, created_at, updated_at
		) VALUES ($1, $2, '', '', $3, $4, $5, $6, TRUE, $7, $8, $8)`,
		userID,
		req.Email,
		string(req.ScopeType),
		nullableUUID(req.ProviderID),
		nullableUUID(req.TenantID),
		identity.RoleOwner,
		string(identity.StatusInvited),
		ts,
	)
	if err != nil {
		if isUniqueViolation(err, "uq_users_email") {
			return port.OwnerProvisionResult{}, identity.ErrEmailAlreadyExists
		}
		return port.OwnerProvisionResult{}, fmt.Errorf("insert owner user: %w", err)
	}

	_, err = q.Exec(ctx,
		`INSERT INTO owner_invitations (
			id, user_id, scope_type, provider_id, tenant_id, email, token_hash,
			status, attempts, last_error, expires_at, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0, '', $9, $10, $10)`,
		invID,
		userID,
		string(req.ScopeType),
		nullableUUID(req.ProviderID),
		nullableUUID(req.TenantID),
		req.Email,
		tokenHash,
		string(identity.InvitationPending),
		expiresAt,
		ts,
	)
	if err != nil {
		return port.OwnerProvisionResult{}, fmt.Errorf("insert owner invitation: %w", err)
	}

	return port.OwnerProvisionResult{
		UserID:       userID,
		InvitationID: invID,
		RawToken:     rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// GetPendingOwnerInvitation returns the latest non-accepted invitation for a provider or tenant.
func (p *UserProvisioner) GetPendingOwnerInvitation(ctx context.Context, scopeType identity.ScopeType, providerID, tenantID string) (port.OwnerInvitation, error) {
	q := querierFromContext(ctx, p.db)
	var inv port.OwnerInvitation
	var scopeStr, statusStr string
	var pid, tid *string

	err := q.QueryRow(ctx,
		`SELECT id, user_id, scope_type, provider_id::text, tenant_id::text, email, status, attempts, last_error, expires_at
		 FROM owner_invitations
		 WHERE scope_type = $1
		   AND ($2::uuid IS NULL OR provider_id = $2::uuid)
		   AND ($3::uuid IS NULL OR tenant_id = $3::uuid)
		   AND status IN ('pending', 'failed', 'sent')
		 ORDER BY created_at DESC
		 LIMIT 1`,
		string(scopeType),
		nullableUUID(providerID),
		nullableUUID(tenantID),
	).Scan(&inv.ID, &inv.UserID, &scopeStr, &pid, &tid, &inv.Email, &statusStr, &inv.Attempts, &inv.LastError, &inv.ExpiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return port.OwnerInvitation{}, identity.ErrInvitationNotFound
		}
		return port.OwnerInvitation{}, err
	}
	inv.ScopeType = identity.ScopeType(scopeStr)
	inv.Status = identity.InvitationStatus(statusStr)
	if pid != nil {
		inv.ProviderID = *pid
	}
	if tid != nil {
		inv.TenantID = *tid
	}
	return inv, nil
}

// RegenerateInvitationToken issues a fresh invitation token and resets status to pending.
func (p *UserProvisioner) RegenerateInvitationToken(ctx context.Context, invitationID string, now time.Time) (port.OwnerProvisionResult, error) {
	q := querierFromContext(ctx, p.db)
	rawToken, tokenHash, err := generateInviteToken()
	if err != nil {
		return port.OwnerProvisionResult{}, fmt.Errorf("generate invite token: %w", err)
	}
	ts := now.UTC()
	expiresAt := ts.Add(invitationTTL)
	var userID string
	err = q.QueryRow(ctx,
		`UPDATE owner_invitations
		 SET token_hash = $2, status = $3, expires_at = $4, updated_at = $5
		 WHERE id = $1
		 RETURNING user_id`,
		invitationID, tokenHash, string(identity.InvitationPending), expiresAt, ts,
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return port.OwnerProvisionResult{}, identity.ErrInvitationNotFound
		}
		return port.OwnerProvisionResult{}, fmt.Errorf("regenerate invitation token: %w", err)
	}
	return port.OwnerProvisionResult{
		UserID:       userID,
		InvitationID: invitationID,
		RawToken:     rawToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// MarkInvitationSent records successful email delivery.
func (p *UserProvisioner) MarkInvitationSent(ctx context.Context, invitationID string, sentAt time.Time) error {
	q := querierFromContext(ctx, p.db)
	ts := sentAt.UTC()
	_, err := q.Exec(ctx,
		`UPDATE owner_invitations
		 SET status = $2, attempts = attempts + 1, last_error = '', sent_at = $3, updated_at = $3
		 WHERE id = $1`,
		invitationID, string(identity.InvitationSent), ts,
	)
	return err
}

// MarkInvitationFailed records a failed email delivery attempt for future retry.
func (p *UserProvisioner) MarkInvitationFailed(ctx context.Context, invitationID, errMsg string, now time.Time) error {
	q := querierFromContext(ctx, p.db)
	ts := now.UTC()
	_, err := q.Exec(ctx,
		`UPDATE owner_invitations
		 SET status = $2, attempts = attempts + 1, last_error = $3, updated_at = $4
		 WHERE id = $1`,
		invitationID, string(identity.InvitationFailed), errMsg, ts,
	)
	return err
}

// VerifyPassword verifies the actor's exact password against the stored bcrypt hash.
func (p *UserProvisioner) VerifyPassword(ctx context.Context, userID, password string) error {
	if userID == "" || password == "" {
		return identity.ErrInvalidPassword
	}
	q := querierFromContext(ctx, p.db)
	var hash string
	err := q.QueryRow(ctx,
		`SELECT password_hash FROM users WHERE id = $1 AND deleted_at IS NULL`,
		userID,
	).Scan(&hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return identity.ErrInvalidPassword
		}
		return fmt.Errorf("query user password: %w", err)
	}
	if hash == "" {
		return identity.ErrInvalidPassword
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return identity.ErrInvalidPassword
	}
	return nil
}

func generateInviteToken() (rawToken, tokenHash string, err error) {
	buf := make([]byte, invitationTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	rawToken = hex.EncodeToString(buf)
	sum := sha256.Sum256([]byte(rawToken))
	tokenHash = hex.EncodeToString(sum[:])
	return rawToken, tokenHash, nil
}
