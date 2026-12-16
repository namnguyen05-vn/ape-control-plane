// Package identity holds the user model and its rules. It performs no I/O.
package identity

import "time"

// ScopeType identifies the organizational boundary of an account.
type ScopeType string

const (
	// ScopeSystem applies to platform-wide operator accounts.
	ScopeSystem ScopeType = "system"
	// ScopeProvider applies to provider-scoped accounts.
	ScopeProvider ScopeType = "provider"
	// ScopeTenant applies to tenant-scoped accounts.
	ScopeTenant ScopeType = "tenant"
)

// UserStatus tracks the lifecycle state of a user account.
type UserStatus string

const (
	// StatusInvited indicates an account created via invitation pending password setup.
	StatusInvited UserStatus = "invited"
	// StatusActive indicates an activated account that can sign in.
	StatusActive UserStatus = "active"
	// StatusLocked indicates a disabled account.
	StatusLocked UserStatus = "locked"
)

// InvitationStatus tracks delivery of an owner invitation email.
type InvitationStatus string

const (
	// InvitationPending indicates the invitation record was created in the DB transaction.
	InvitationPending InvitationStatus = "pending"
	// InvitationSent indicates the invitation email was delivered.
	InvitationSent InvitationStatus = "sent"
	// InvitationFailed indicates sending failed and can be retried.
	InvitationFailed InvitationStatus = "failed"
	// InvitationAccepted indicates the invited user completed onboarding.
	InvitationAccepted InvitationStatus = "accepted"
)

// User is an account.
type User struct {
	ID         string
	Email      string
	FullName   string
	ScopeType  ScopeType
	ProviderID string
	TenantID   string
	Role       string
	IsOwner    bool
	Status     UserStatus
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  *time.Time
	DeletedBy  string
}
