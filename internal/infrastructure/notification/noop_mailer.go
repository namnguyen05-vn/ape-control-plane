// Package notification provides outbound notification adapters.
package notification

import (
	"context"
	"log/slog"

	"ape-control-plane/internal/application/port"
)

// NoopMailer is a structured-log stub implementation of port.InvitationMailer
// used until the SMTP adapter is configured. It never logs raw invitation tokens.
type NoopMailer struct {
	log *slog.Logger
}

var _ port.InvitationMailer = (*NoopMailer)(nil)

// NewNoopMailer creates a NoopMailer.
func NewNoopMailer(log *slog.Logger) *NoopMailer {
	return &NoopMailer{log: log}
}

// SendOwnerInvitation logs the invitation metadata without exposing the raw token.
func (m *NoopMailer) SendOwnerInvitation(ctx context.Context, msg port.OwnerInvitationEmail) error {
	m.log.InfoContext(ctx, "owner invitation queued (noop mailer)",
		"to", msg.To,
		"orgName", msg.OrgName,
		"scopeType", string(msg.ScopeType),
		"expiresAt", msg.ExpiresAt,
	)
	return nil
}
