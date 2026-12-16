// Package security implements access tokens (HS256 JWT).
package security

import (
	"time"

	"ape-control-plane/internal/domain/identity"

	"github.com/golang-jwt/jwt/v5"
)

type claims struct {
	Username   string   `json:"usr"`
	ProviderID string   `json:"pid,omitempty"`
	TenantID   string   `json:"tid"`
	Roles      []string `json:"roles"`
	ActiveRole string   `json:"role,omitempty"`
	jwt.RegisteredClaims
}

// JWTService signs and verifies HS256 access tokens.
type JWTService struct {
	secret []byte
	issuer string
	ttl    time.Duration
	policy identity.RolePolicy
}

// NewJWTService builds a token service.
func NewJWTService(secret, issuer string, ttl time.Duration, policy identity.RolePolicy) *JWTService {
	return &JWTService{secret: []byte(secret), issuer: issuer, ttl: ttl, policy: policy}
}

// Issue signs a token for the session.
func (s *JWTService) Issue(session identity.Session) (string, error) {
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		Username:   session.Username,
		ProviderID: session.ProviderID,
		TenantID:   session.TenantID,
		Roles:      session.Roles,
		ActiveRole: session.ActiveRole,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   session.UserID,
			Issuer:    s.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}).SignedString(s.secret)
}

// Verify checks algorithm, signature, issuer and expiry, then resolves the
// principal's permissions from the role policy.
func (s *JWTService) Verify(raw string) (identity.Principal, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil || c.Subject == "" {
		return identity.Principal{}, identity.ErrInvalidToken
	}
	return s.policy.PrincipalFor(identity.Session{
		UserID:     c.Subject,
		Username:   c.Username,
		ProviderID: c.ProviderID,
		TenantID:   c.TenantID,
		Roles:      c.Roles,
		ActiveRole: c.ActiveRole,
		ExpiresAt:  c.ExpiresAt.Time,
	}), nil
}
