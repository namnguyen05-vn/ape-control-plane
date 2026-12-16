package tenant

import (
	"net/http"
	"strings"
	"time"

	"ape-control-plane/internal/domain/apperror"
	domaintenant "ape-control-plane/internal/domain/tenant"
)

type permissionPlanResponse struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sortOrder"`
}

func toPermissionPlanResponse(p domaintenant.PermissionPlan) permissionPlanResponse {
	return permissionPlanResponse{
		Code:        string(p.Code),
		Name:        p.Name,
		Description: p.Description,
		SortOrder:   p.SortOrder,
	}
}

type createTenantRequest struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	PlanCode     string `json:"planCode"`
	OwnerEmail   string `json:"ownerEmail"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	ContactPhone string `json:"contactPhone"`
	Description  string `json:"description"`
}

func (r createTenantRequest) toDomain() domaintenant.CreateInput {
	return domaintenant.CreateInput{
		Name:       r.Name,
		Code:       r.Code,
		PlanCode:   domaintenant.PlanCode(r.PlanCode),
		OwnerEmail: r.OwnerEmail,
		Contact: domaintenant.Contact{
			Name:  r.ContactName,
			Email: r.ContactEmail,
			Phone: r.ContactPhone,
		},
		Description: r.Description,
	}
}

type updateTenantRequest struct {
	Name         string `json:"name"`
	PlanCode     string `json:"planCode"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	ContactPhone string `json:"contactPhone"`
	Description  string `json:"description"`
}

func (r updateTenantRequest) toDomain() domaintenant.UpdateInput {
	return domaintenant.UpdateInput{
		Name:     r.Name,
		PlanCode: domaintenant.PlanCode(r.PlanCode),
		Contact: domaintenant.Contact{
			Name:  r.ContactName,
			Email: r.ContactEmail,
			Phone: r.ContactPhone,
		},
		Description: r.Description,
	}
}

type lockTenantRequest struct {
	ConfirmName string `json:"confirmName"`
}

type deleteTenantRequest struct {
	Password string `json:"password"`
}

type contactDTO struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type apStatusDTO struct {
	Total    int `json:"total"`
	Online   int `json:"online"`
	Alerting int `json:"alerting"`
	Offline  int `json:"offline"`
	Dormant  int `json:"dormant"`
}

type alarmSummaryDTO struct {
	Critical int `json:"critical"`
	Major    int `json:"major"`
	Minor    int `json:"minor"`
	Warning  int `json:"warning"`
}

type tenantStatsDTO struct {
	SiteCount        int             `json:"siteCount"`
	ConnectedClients int             `json:"connectedClients"`
	APStatus         apStatusDTO     `json:"apStatus"`
	OpenAlarms       alarmSummaryDTO `json:"openAlarms"`
}

type tenantResponse struct {
	ID          string         `json:"id"`
	ProviderID  string         `json:"providerId"`
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	Status      string         `json:"status"`
	PlanCode    string         `json:"planCode"`
	OwnerEmail  string         `json:"ownerEmail"`
	Contact     contactDTO     `json:"contact"`
	Description string         `json:"description"`
	Stats       tenantStatsDTO `json:"stats"`
	LockedAt    *time.Time     `json:"lockedAt"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

func toTenantResponse(t domaintenant.Tenant) tenantResponse {
	return tenantResponse{
		ID:         t.ID,
		ProviderID: t.ProviderID,
		Code:       t.Code,
		Name:       t.Name,
		Status:     string(t.Status),
		PlanCode:   string(t.PlanCode),
		OwnerEmail: t.OwnerEmail,
		Contact: contactDTO{
			Name:  t.Contact.Name,
			Email: t.Contact.Email,
			Phone: t.Contact.Phone,
		},
		Description: t.Description,
		Stats: tenantStatsDTO{
			SiteCount:        t.Stats.SiteCount,
			ConnectedClients: t.Stats.ConnectedClients,
			APStatus: apStatusDTO{
				Total:    t.Stats.APStatus.Total,
				Online:   t.Stats.APStatus.Online,
				Alerting: t.Stats.APStatus.Alerting,
				Offline:  t.Stats.APStatus.Offline,
				Dormant:  t.Stats.APStatus.Dormant,
			},
			OpenAlarms: alarmSummaryDTO{
				Critical: t.Stats.OpenAlarms.Critical,
				Major:    t.Stats.OpenAlarms.Major,
				Minor:    t.Stats.OpenAlarms.Minor,
				Warning:  t.Stats.OpenAlarms.Warning,
			},
		},
		LockedAt:  t.LockedAt,
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}
}

func parseListFilter(r *http.Request) (domaintenant.ListFilter, error) {
	q := r.URL.Query()
	filter := domaintenant.ListFilter{
		Search:    strings.TrimSpace(q.Get("search")),
		SortBy:    q.Get("sortBy"),
		SortOrder: q.Get("sortOrder"),
	}
	if s := q.Get("status"); s != "" {
		st := domaintenant.Status(s)
		if st != domaintenant.StatusActive && st != domaintenant.StatusLocked {
			return domaintenant.ListFilter{}, apperror.Invalid("status", "status must be active or locked")
		}
		filter.Status = st
	}
	if pc := q.Get("planCode"); pc != "" {
		plan := domaintenant.PlanCode(pc)
		if !plan.IsValid() {
			return domaintenant.ListFilter{}, domaintenant.ErrPlanInvalid
		}
		filter.PlanCode = plan
	}
	if raw := q.Get("createdFrom"); raw != "" {
		t, err := parseQueryTime(raw, "createdFrom")
		if err != nil {
			return domaintenant.ListFilter{}, err
		}
		filter.CreatedFrom = &t
	}
	if raw := q.Get("createdTo"); raw != "" {
		t, err := parseQueryTime(raw, "createdTo")
		if err != nil {
			return domaintenant.ListFilter{}, err
		}
		filter.CreatedTo = &t
	}
	return filter, nil
}

func parseQueryTime(raw, field string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, apperror.Invalid(field, field+" must be an RFC3339 timestamp or YYYY-MM-DD date")
}
