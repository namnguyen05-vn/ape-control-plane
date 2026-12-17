package provider

import (
	"net/http"
	"strings"
	"time"

	"ape-control-plane/internal/domain/apperror"
	domainprovider "ape-control-plane/internal/domain/provider"
)

type createProviderRequest struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	OwnerEmail   string `json:"ownerEmail"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	ContactPhone string `json:"contactPhone"`
	Address      string `json:"address"`
	Description  string `json:"description"`
}

func (r createProviderRequest) toDomain() domainprovider.CreateInput {
	return domainprovider.CreateInput{
		Name:       r.Name,
		Code:       r.Code,
		OwnerEmail: r.OwnerEmail,
		Contact: domainprovider.Contact{
			Name:  r.ContactName,
			Email: r.ContactEmail,
			Phone: r.ContactPhone,
		},
		Address:     r.Address,
		Description: r.Description,
	}
}

type updateProviderRequest struct {
	Name         string `json:"name"`
	ContactName  string `json:"contactName"`
	ContactEmail string `json:"contactEmail"`
	ContactPhone string `json:"contactPhone"`
	Address      string `json:"address"`
	Description  string `json:"description"`
}

func (r updateProviderRequest) toDomain() domainprovider.UpdateInput {
	return domainprovider.UpdateInput{
		Name: r.Name,
		Contact: domainprovider.Contact{
			Name:  r.ContactName,
			Email: r.ContactEmail,
			Phone: r.ContactPhone,
		},
		Address:     r.Address,
		Description: r.Description,
	}
}

type lockProviderRequest struct {
	ConfirmName string `json:"confirmName"`
}

type deleteProviderRequest struct {
	Password string `json:"password"`
}

type contactDTO struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

type licenseSummaryDTO struct {
	State         string     `json:"state"`
	ExpiresAt     *time.Time `json:"expiresAt"`
	Used          int        `json:"used"`
	Capacity      int        `json:"capacity"`
	GraceDaysLeft int        `json:"graceDaysLeft"`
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

type providerStatsDTO struct {
	TenantCount int               `json:"tenantCount"`
	License     licenseSummaryDTO `json:"license"`
	APStatus    apStatusDTO       `json:"apStatus"`
	OpenAlarms  alarmSummaryDTO   `json:"openAlarms"`
}

type providerResponse struct {
	ID          string           `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Status      string           `json:"status"`
	IsInternal  bool             `json:"isInternal"`
	OwnerEmail  string           `json:"ownerEmail"`
	Contact     contactDTO       `json:"contact"`
	Address     string           `json:"address"`
	Description string           `json:"description"`
	Stats       providerStatsDTO `json:"stats"`
	LockedAt    *time.Time       `json:"lockedAt"`
	CreatedAt   time.Time        `json:"createdAt"`
	UpdatedAt   time.Time        `json:"updatedAt"`
}

func toProviderResponse(p domainprovider.Provider) providerResponse {
	licenseState := string(p.Stats.License.State)
	if licenseState == "" {
		licenseState = string(domainprovider.LicenseNone)
	}
	return providerResponse{
		ID:         p.ID,
		Code:       p.Code,
		Name:       p.Name,
		Status:     string(p.Status),
		IsInternal: p.IsInternal,
		OwnerEmail: p.OwnerEmail,
		Contact: contactDTO{
			Name:  p.Contact.Name,
			Email: p.Contact.Email,
			Phone: p.Contact.Phone,
		},
		Address:     p.Address,
		Description: p.Description,
		Stats: providerStatsDTO{
			TenantCount: p.Stats.TenantCount,
			License: licenseSummaryDTO{
				State:         licenseState,
				ExpiresAt:     p.Stats.License.ExpiresAt,
				Used:          p.Stats.License.Used,
				Capacity:      p.Stats.License.Capacity,
				GraceDaysLeft: p.Stats.License.GraceDaysLeft,
			},
			APStatus: apStatusDTO{
				Total:    p.Stats.APStatus.Total,
				Online:   p.Stats.APStatus.Online,
				Alerting: p.Stats.APStatus.Alerting,
				Offline:  p.Stats.APStatus.Offline,
				Dormant:  p.Stats.APStatus.Dormant,
			},
			OpenAlarms: alarmSummaryDTO{
				Critical: p.Stats.OpenAlarms.Critical,
				Major:    p.Stats.OpenAlarms.Major,
				Minor:    p.Stats.OpenAlarms.Minor,
				Warning:  p.Stats.OpenAlarms.Warning,
			},
		},
		LockedAt:  p.LockedAt,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

func parseListFilter(r *http.Request) (domainprovider.ListFilter, error) {
	q := r.URL.Query()
	filter := domainprovider.ListFilter{
		Search:    strings.TrimSpace(q.Get("search")),
		SortBy:    q.Get("sortBy"),
		SortOrder: q.Get("sortOrder"),
	}
	if s := q.Get("status"); s != "" {
		st := domainprovider.Status(s)
		if st != domainprovider.StatusActive && st != domainprovider.StatusLocked {
			return domainprovider.ListFilter{}, apperror.Invalid("status", "status must be active or locked")
		}
		filter.Status = st
	}
	if ls := q.Get("licenseState"); ls != "" {
		state := domainprovider.LicenseState(ls)
		switch state {
		case domainprovider.LicenseNone, domainprovider.LicenseValid, domainprovider.LicenseExpiring, domainprovider.LicenseGrace, domainprovider.LicenseExpired:
			filter.LicenseState = state
		default:
			return domainprovider.ListFilter{}, apperror.Invalid("licenseState", "invalid licenseState")
		}
	}
	if raw := q.Get("createdFrom"); raw != "" {
		t, err := parseQueryTime(raw, "createdFrom", false)
		if err != nil {
			return domainprovider.ListFilter{}, err
		}
		filter.CreatedFrom = &t
	}
	if raw := q.Get("createdTo"); raw != "" {
		t, err := parseQueryTime(raw, "createdTo", true)
		if err != nil {
			return domainprovider.ListFilter{}, err
		}
		filter.CreatedTo = &t
	}
	return filter, nil
}

func parseQueryTime(raw, field string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		t = t.UTC()
		if endOfDay {
			return t.Add(24*time.Hour - time.Nanosecond), nil
		}
		return t, nil
	}
	return time.Time{}, apperror.Invalid(field, field+" must be an RFC3339 timestamp or YYYY-MM-DD date")
}
