package tenant

import "time"

// PlanCode identifies one of the three built-in tenant permission plans.
type PlanCode string

const (
	// PlanFullyManaged gives full control to the provider; tenant users have read-only access.
	PlanFullyManaged PlanCode = "fully_managed"
	// PlanCoManaged lets the tenant manage sites, SSIDs, radio, and reboots with restrictions.
	PlanCoManaged PlanCode = "co_managed"
	// PlanSelfService lets the tenant manage everything within its product ceiling.
	PlanSelfService PlanCode = "self_service"
)

// IsValid reports whether code is one of the built-in permission plans.
func (c PlanCode) IsValid() bool {
	switch c {
	case PlanFullyManaged, PlanCoManaged, PlanSelfService:
		return true
	default:
		return false
	}
}

// PermissionPlan describes a selectable tenant capability tier.
type PermissionPlan struct {
	Code        PlanCode
	Name        string
	Description string
	SortOrder   int
	CreatedAt   time.Time
}
