package provider

import (
	"net/mail"
	"strings"
	"time"

	"ape-control-plane/internal/domain/apperror"

	"github.com/google/uuid"
)

const (
	// InternalProviderID is the fixed UUID of the built-in Operator Internal provider.
	InternalProviderID = "00000000-0000-0000-0000-000000000001"
	maxCodeLength      = 64
)

// Status indicates whether a provider can access the control plane.
type Status string

const (
	// StatusActive indicates an operational provider.
	StatusActive Status = "active"
	// StatusLocked indicates a locked provider whose users cannot sign in.
	StatusLocked Status = "locked"
)

// LicenseState represents the provider's aggregated license health.
type LicenseState string

const (
	// LicenseNone indicates no license is currently granted.
	LicenseNone LicenseState = "none"
	// LicenseValid indicates an active license within validity bounds.
	LicenseValid LicenseState = "valid"
	// LicenseExpiring indicates a license approaching expiration.
	LicenseExpiring LicenseState = "expiring"
	// LicenseGrace indicates an expired license currently in grace period.
	LicenseGrace LicenseState = "grace"
	// LicenseExpired indicates an expired license past grace period.
	LicenseExpired LicenseState = "expired"
)

// Contact holds administrative contact details for a provider.
type Contact struct {
	Name  string
	Email string
	Phone string
}

// LicenseSummary holds license capacity and state metrics for display.
type LicenseSummary struct {
	State         LicenseState
	ExpiresAt     *time.Time
	Used          int
	Capacity      int
	GraceDaysLeft int
}

// APStatusSummary holds aggregated AP state counts for a provider.
type APStatusSummary struct {
	Total    int
	Online   int
	Alerting int
	Offline  int
	Dormant  int
}

// AlarmSummary holds open alarm counts grouped by severity.
type AlarmSummary struct {
	Critical int
	Major    int
	Minor    int
	Warning  int
}

// Stats aggregates operational counters displayed in Provider list & details.
type Stats struct {
	TenantCount int
	License     LicenseSummary
	APStatus    APStatusSummary
	OpenAlarms  AlarmSummary
}

// Provider is an organization managed at the System level.
type Provider struct {
	ID          string
	Code        string
	Name        string
	Status      Status
	IsInternal  bool
	OwnerEmail  string
	OwnerUserID string
	Contact     Contact
	Address     string
	Description string
	LockedAt    *time.Time
	LockedBy    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
	DeletedBy   string
	Stats       Stats
}

// CreateInput holds fields accepted when creating a provider.
type CreateInput struct {
	Name        string
	Code        string
	OwnerEmail  string
	Contact     Contact
	Address     string
	Description string
}

// UpdateInput holds mutable fields accepted when updating a provider.
// Code, OwnerEmail, IsInternal, and Status cannot be changed via Update.
type UpdateInput struct {
	Name        string
	Contact     Contact
	Address     string
	Description string
}

// ListFilter filters and sorts provider listings.
type ListFilter struct {
	Search       string
	Status       Status
	LicenseState LicenseState
	CreatedFrom  *time.Time
	CreatedTo    *time.Time
	SortBy       string
	SortOrder    string
}

// NormalizeCode converts raw code input to uppercase.
func NormalizeCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// ValidateCode checks that code is non-empty, <= 64 chars, and contains only A-Z and 0-9.
func ValidateCode(code string) error {
	if code == "" {
		return ErrCodeRequired
	}
	if len(code) > maxCodeLength {
		return ErrCodeInvalid
	}
	for i := 0; i < len(code); i++ {
		c := code[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return ErrCodeInvalid
		}
	}
	return nil
}

// NewProvider validates input and constructs a new active Provider.
func NewProvider(in CreateInput, now time.Time) (Provider, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Provider{}, ErrNameRequired
	}
	code := NormalizeCode(in.Code)
	if err := ValidateCode(code); err != nil {
		return Provider{}, err
	}
	ownerEmail := strings.TrimSpace(in.OwnerEmail)
	if ownerEmail == "" {
		return Provider{}, ErrOwnerEmailRequired
	}
	if err := validateEmail(ownerEmail, "ownerEmail"); err != nil {
		return Provider{}, err
	}
	contactEmail := strings.TrimSpace(in.Contact.Email)
	if contactEmail != "" {
		if err := validateEmail(contactEmail, "contactEmail"); err != nil {
			return Provider{}, err
		}
	}
	ts := now.UTC()
	return Provider{
		ID:         uuid.NewString(),
		Code:       code,
		Name:       name,
		Status:     StatusActive,
		IsInternal: false,
		OwnerEmail: ownerEmail,
		Contact: Contact{
			Name:  strings.TrimSpace(in.Contact.Name),
			Email: contactEmail,
			Phone: strings.TrimSpace(in.Contact.Phone),
		},
		Address:     strings.TrimSpace(in.Address),
		Description: strings.TrimSpace(in.Description),
		CreatedAt:   ts,
		UpdatedAt:   ts,
	}, nil
}

// Update applies mutable field changes to a provider.
func (p *Provider) Update(in UpdateInput, now time.Time) error {
	if p.DeletedAt != nil {
		return ErrNotFound
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return ErrNameRequired
	}
	contactEmail := strings.TrimSpace(in.Contact.Email)
	if contactEmail != "" {
		if err := validateEmail(contactEmail, "contactEmail"); err != nil {
			return err
		}
	}
	p.Name = name
	p.Contact = Contact{
		Name:  strings.TrimSpace(in.Contact.Name),
		Email: contactEmail,
		Phone: strings.TrimSpace(in.Contact.Phone),
	}
	p.Address = strings.TrimSpace(in.Address)
	p.Description = strings.TrimSpace(in.Description)
	p.UpdatedAt = now.UTC()
	return nil
}

// Lock locks the provider after checking Operator Internal protection and exact name confirmation.
func (p *Provider) Lock(actorID, confirmName string, now time.Time) error {
	if p.DeletedAt != nil {
		return ErrNotFound
	}
	if p.IsInternal {
		return ErrInternalProtected
	}
	if p.Status == StatusLocked {
		return ErrAlreadyLocked
	}
	if confirmName != p.Name {
		return ErrConfirmNameMismatch
	}
	ts := now.UTC()
	p.Status = StatusLocked
	p.LockedAt = &ts
	p.LockedBy = actorID
	p.UpdatedAt = ts
	return nil
}

// Unlock restores a locked provider to active status.
func (p *Provider) Unlock(now time.Time) error {
	if p.DeletedAt != nil {
		return ErrNotFound
	}
	if p.Status != StatusLocked {
		return ErrNotLocked
	}
	ts := now.UTC()
	p.Status = StatusActive
	p.LockedAt = nil
	p.LockedBy = ""
	p.UpdatedAt = ts
	return nil
}

// MarkDeleted soft-deletes the provider after checking Operator Internal protection.
func (p *Provider) MarkDeleted(actorID string, now time.Time) error {
	if p.DeletedAt != nil {
		return ErrNotFound
	}
	if p.IsInternal {
		return ErrInternalProtected
	}
	ts := now.UTC()
	p.DeletedAt = &ts
	p.DeletedBy = actorID
	p.UpdatedAt = ts
	return nil
}

func validateEmail(raw, field string) error {
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw || !strings.Contains(raw, "@") {
		return apperror.Invalid(field, "invalid email address")
	}
	return nil
}
