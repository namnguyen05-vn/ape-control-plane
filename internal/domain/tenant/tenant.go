package tenant

import (
	"net/mail"
	"strings"
	"time"

	"ape-control-plane/internal/domain/apperror"

	"github.com/google/uuid"
)

const maxCodeLength = 64

// Status indicates whether a tenant can access the control plane.
type Status string

const (
	// StatusActive indicates an operational tenant.
	StatusActive Status = "active"
	// StatusLocked indicates a locked tenant whose users cannot sign in.
	StatusLocked Status = "locked"
)

// Contact holds administrative contact details for a tenant.
type Contact struct {
	Name  string
	Email string
	Phone string
}

// APStatusSummary holds aggregated AP state counts for a tenant.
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

// Stats aggregates operational counters displayed in Tenant list & details.
type Stats struct {
	SiteCount        int
	ConnectedClients int
	APStatus         APStatusSummary
	OpenAlarms       AlarmSummary
}

// Tenant is an enterprise customer belonging to a single Provider.
type Tenant struct {
	ID          string
	ProviderID  string
	Code        string
	Name        string
	Status      Status
	PlanCode    PlanCode
	OwnerEmail  string
	OwnerUserID string
	Contact     Contact
	Description string
	LockedAt    *time.Time
	LockedBy    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
	DeletedBy   string
	Stats       Stats
}

// CreateInput holds fields accepted when creating a tenant.
type CreateInput struct {
	Name        string
	Code        string
	PlanCode    PlanCode
	OwnerEmail  string
	Contact     Contact
	Description string
}

// UpdateInput holds mutable fields accepted when updating a tenant.
// Code, OwnerEmail, ProviderID, and Status cannot be changed via Update.
type UpdateInput struct {
	Name        string
	PlanCode    PlanCode
	Contact     Contact
	Description string
}

// ListFilter filters and sorts tenant listings within a provider.
type ListFilter struct {
	Search      string
	Status      Status
	PlanCode    PlanCode
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	SortBy      string
	SortOrder   string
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

// NewTenant validates input and constructs a new active Tenant under providerID.
func NewTenant(providerID string, in CreateInput, now time.Time) (Tenant, error) {
	if strings.TrimSpace(providerID) == "" {
		return Tenant{}, ErrProviderNotFound
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Tenant{}, ErrNameRequired
	}
	code := NormalizeCode(in.Code)
	if err := ValidateCode(code); err != nil {
		return Tenant{}, err
	}
	if !in.PlanCode.IsValid() {
		return Tenant{}, ErrPlanInvalid
	}
	ownerEmail := strings.TrimSpace(in.OwnerEmail)
	if ownerEmail == "" {
		return Tenant{}, ErrOwnerEmailRequired
	}
	if err := validateEmail(ownerEmail, "ownerEmail"); err != nil {
		return Tenant{}, err
	}
	contactEmail := strings.TrimSpace(in.Contact.Email)
	if contactEmail != "" {
		if err := validateEmail(contactEmail, "contactEmail"); err != nil {
			return Tenant{}, err
		}
	}
	ts := now.UTC()
	return Tenant{
		ID:         uuid.NewString(),
		ProviderID: providerID,
		Code:       code,
		Name:       name,
		Status:     StatusActive,
		PlanCode:   in.PlanCode,
		OwnerEmail: ownerEmail,
		Contact: Contact{
			Name:  strings.TrimSpace(in.Contact.Name),
			Email: contactEmail,
			Phone: strings.TrimSpace(in.Contact.Phone),
		},
		Description: strings.TrimSpace(in.Description),
		CreatedAt:   ts,
		UpdatedAt:   ts,
	}, nil
}

// Update applies mutable field changes to a tenant, including switching permission plan.
func (t *Tenant) Update(in UpdateInput, now time.Time) error {
	if t.DeletedAt != nil {
		return ErrNotFound
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return ErrNameRequired
	}
	if !in.PlanCode.IsValid() {
		return ErrPlanInvalid
	}
	contactEmail := strings.TrimSpace(in.Contact.Email)
	if contactEmail != "" {
		if err := validateEmail(contactEmail, "contactEmail"); err != nil {
			return err
		}
	}
	t.Name = name
	t.PlanCode = in.PlanCode
	t.Contact = Contact{
		Name:  strings.TrimSpace(in.Contact.Name),
		Email: contactEmail,
		Phone: strings.TrimSpace(in.Contact.Phone),
	}
	t.Description = strings.TrimSpace(in.Description)
	t.UpdatedAt = now.UTC()
	return nil
}

// Lock locks the tenant after verifying exact name confirmation.
func (t *Tenant) Lock(actorID, confirmName string, now time.Time) error {
	if t.DeletedAt != nil {
		return ErrNotFound
	}
	if t.Status == StatusLocked {
		return ErrAlreadyLocked
	}
	if confirmName != t.Name {
		return ErrConfirmNameMismatch
	}
	ts := now.UTC()
	t.Status = StatusLocked
	t.LockedAt = &ts
	t.LockedBy = actorID
	t.UpdatedAt = ts
	return nil
}

// Unlock restores a locked tenant to active status.
func (t *Tenant) Unlock(now time.Time) error {
	if t.DeletedAt != nil {
		return ErrNotFound
	}
	if t.Status != StatusLocked {
		return ErrNotLocked
	}
	ts := now.UTC()
	t.Status = StatusActive
	t.LockedAt = nil
	t.LockedBy = ""
	t.UpdatedAt = ts
	return nil
}

// MarkDeleted soft-deletes the tenant.
func (t *Tenant) MarkDeleted(actorID string, now time.Time) error {
	if t.DeletedAt != nil {
		return ErrNotFound
	}
	ts := now.UTC()
	t.DeletedAt = &ts
	t.DeletedBy = actorID
	t.UpdatedAt = ts
	return nil
}

func validateEmail(raw, field string) error {
	addr, err := mail.ParseAddress(raw)
	if err != nil || addr.Address != raw || !strings.Contains(raw, "@") {
		return apperror.Invalid(field, "invalid email address")
	}
	return nil
}
