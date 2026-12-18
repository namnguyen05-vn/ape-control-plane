package tenant

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	domainprovider "ape-control-plane/internal/domain/provider"
	domaintenant "ape-control-plane/internal/domain/tenant"
)

type fakeTransactor struct {
	onBegin    func()
	onCommit   func()
	onRollback func()
}

func (f *fakeTransactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if f.onBegin != nil {
		f.onBegin()
	}
	if err := fn(ctx); err != nil {
		if f.onRollback != nil {
			f.onRollback()
		}
		return err
	}
	if f.onCommit != nil {
		f.onCommit()
	}
	return nil
}

type fakeProviderRepo struct {
	items map[string]domainprovider.Provider
	err   error
}

func (f *fakeProviderRepo) List(context.Context, domainprovider.ListFilter, port.PageRequest) (port.Page[domainprovider.Provider], error) {
	return port.Page[domainprovider.Provider]{}, nil
}

func (f *fakeProviderRepo) GetByID(_ context.Context, id string) (domainprovider.Provider, error) {
	if f.err != nil {
		return domainprovider.Provider{}, f.err
	}
	p, ok := f.items[id]
	if !ok {
		return domainprovider.Provider{}, domainprovider.ErrNotFound
	}
	return p, nil
}

func (f *fakeProviderRepo) GetByIDForUpdate(ctx context.Context, id string) (domainprovider.Provider, error) {
	return f.GetByID(ctx, id)
}

func (f *fakeProviderRepo) Create(context.Context, domainprovider.Provider) error { return nil }
func (f *fakeProviderRepo) SetOwnerUserID(context.Context, string, string) error  { return nil }
func (f *fakeProviderRepo) Update(context.Context, domainprovider.Provider) error { return nil }
func (f *fakeProviderRepo) UpdateStatus(context.Context, domainprovider.Provider) error {
	return nil
}
func (f *fakeProviderRepo) SoftDelete(context.Context, string, string, time.Time) error {
	return nil
}

type fakeTenantRepo struct {
	plans      []domaintenant.PermissionPlan
	tenants    map[string]domaintenant.Tenant
	staging    map[string]domaintenant.Tenant
	inTx       bool
	createErr  error
	setOwnerEr error
	updateErr  error
	statusErr  error
	listErr    error
	calls      []string
	lastFilter domaintenant.ListFilter
	lastPage   port.PageRequest
}

func newFakeTenantRepo() *fakeTenantRepo {
	return &fakeTenantRepo{
		plans: []domaintenant.PermissionPlan{
			{Code: domaintenant.PlanFullyManaged, Name: "Fully managed", SortOrder: 1},
			{Code: domaintenant.PlanCoManaged, Name: "Co-managed", SortOrder: 2},
			{Code: domaintenant.PlanSelfService, Name: "Self-service", SortOrder: 3},
		},
		tenants: make(map[string]domaintenant.Tenant),
	}
}

func (f *fakeTenantRepo) beginTx() {
	f.inTx = true
	f.staging = make(map[string]domaintenant.Tenant, len(f.tenants))
	for k, v := range f.tenants {
		f.staging[k] = v
	}
}

func (f *fakeTenantRepo) commitTx() {
	f.tenants = f.staging
	f.staging = nil
	f.inTx = false
}

func (f *fakeTenantRepo) rollbackTx() {
	f.staging = nil
	f.inTx = false
}

func (f *fakeTenantRepo) store() map[string]domaintenant.Tenant {
	if f.inTx && f.staging != nil {
		return f.staging
	}
	return f.tenants
}

func (f *fakeTenantRepo) ListPlans(context.Context) ([]domaintenant.PermissionPlan, error) {
	f.calls = append(f.calls, "list_plans")
	return append([]domaintenant.PermissionPlan(nil), f.plans...), nil
}

func (f *fakeTenantRepo) ListByProvider(_ context.Context, providerID string, filter domaintenant.ListFilter, page port.PageRequest) (port.Page[domaintenant.Tenant], error) {
	f.calls = append(f.calls, "list_by_provider")
	f.lastFilter = filter
	f.lastPage = page
	if f.listErr != nil {
		return port.Page[domaintenant.Tenant]{}, f.listErr
	}
	var matched []domaintenant.Tenant
	for _, t := range f.store() {
		if t.ProviderID == providerID && t.DeletedAt == nil {
			matched = append(matched, t)
		}
	}
	return port.Page[domaintenant.Tenant]{
		Items:       matched,
		Total:       len(matched),
		PageRequest: page,
	}, nil
}

func (f *fakeTenantRepo) GetByID(_ context.Context, providerID, tenantID string) (domaintenant.Tenant, error) {
	f.calls = append(f.calls, "get_by_id")
	t, ok := f.store()[tenantID]
	if !ok || t.ProviderID != providerID || t.DeletedAt != nil {
		return domaintenant.Tenant{}, domaintenant.ErrNotFound
	}
	return t, nil
}

func (f *fakeTenantRepo) Create(_ context.Context, t domaintenant.Tenant) error {
	f.calls = append(f.calls, "create_tenant")
	if f.createErr != nil {
		return f.createErr
	}
	for _, existing := range f.store() {
		if existing.ProviderID == t.ProviderID && existing.Code == t.Code {
			return domaintenant.ErrCodeAlreadyExists
		}
	}
	f.store()[t.ID] = t
	return nil
}

func (f *fakeTenantRepo) SetOwnerUserID(_ context.Context, providerID, tenantID, ownerUserID string) error {
	f.calls = append(f.calls, "set_owner_user_id")
	if f.setOwnerEr != nil {
		return f.setOwnerEr
	}
	t, ok := f.store()[tenantID]
	if !ok || t.ProviderID != providerID {
		return domaintenant.ErrNotFound
	}
	t.OwnerUserID = ownerUserID
	f.store()[tenantID] = t
	return nil
}

func (f *fakeTenantRepo) Update(_ context.Context, t domaintenant.Tenant) error {
	f.calls = append(f.calls, "update_tenant")
	if f.updateErr != nil {
		return f.updateErr
	}
	if _, ok := f.store()[t.ID]; !ok {
		return domaintenant.ErrNotFound
	}
	f.store()[t.ID] = t
	return nil
}

func (f *fakeTenantRepo) UpdateStatus(_ context.Context, t domaintenant.Tenant) error {
	f.calls = append(f.calls, "update_status")
	if f.statusErr != nil {
		return f.statusErr
	}
	if _, ok := f.store()[t.ID]; !ok {
		return domaintenant.ErrNotFound
	}
	f.store()[t.ID] = t
	return nil
}

func (f *fakeTenantRepo) SoftDelete(context.Context, string, string, string, time.Time) error {
	return nil
}

type fakeMetricsReader struct {
	stats map[string]domaintenant.Stats
	err   error
	calls [][]string
}

func (f *fakeMetricsReader) GetTenantStats(_ context.Context, tenantIDs []string) (map[string]domaintenant.Stats, error) {
	f.calls = append(f.calls, append([]string(nil), tenantIDs...))
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]domaintenant.Stats, len(tenantIDs))
	for _, id := range tenantIDs {
		if st, ok := f.stats[id]; ok {
			out[id] = st
		}
	}
	return out, nil
}

type fakeProvisioner struct {
	calls         *[]string
	provisionRes  port.OwnerProvisionResult
	provisionErr  error
	pendingInv    port.OwnerInvitation
	pendingInvErr error
	regenRes      port.OwnerProvisionResult
	regenErr      error
	sentIDs       []string
	failedInvErrs map[string]string
	markSentErr   error
	markFailedErr error
}

func (f *fakeProvisioner) ProvisionOwner(_ context.Context, req port.OwnerProvisionRequest, now time.Time) (port.OwnerProvisionResult, error) {
	if f.calls != nil {
		*f.calls = append(*f.calls, "provision_owner")
	}
	if f.provisionErr != nil {
		return port.OwnerProvisionResult{}, f.provisionErr
	}
	res := f.provisionRes
	if res.UserID == "" {
		res.UserID = "user-owner-1"
	}
	if res.InvitationID == "" {
		res.InvitationID = "inv-1"
	}
	if res.RawToken == "" {
		res.RawToken = "raw-token-1"
	}
	if res.ExpiresAt.IsZero() {
		res.ExpiresAt = now.Add(72 * time.Hour)
	}
	return res, nil
}

func (f *fakeProvisioner) GetPendingOwnerInvitation(context.Context, identity.ScopeType, string, string) (port.OwnerInvitation, error) {
	if f.calls != nil {
		*f.calls = append(*f.calls, "get_pending_invitation")
	}
	if f.pendingInvErr != nil {
		return port.OwnerInvitation{}, f.pendingInvErr
	}
	return f.pendingInv, nil
}

func (f *fakeProvisioner) RegenerateInvitationToken(_ context.Context, _ string, now time.Time) (port.OwnerProvisionResult, error) {
	if f.calls != nil {
		*f.calls = append(*f.calls, "regenerate_token")
	}
	if f.regenErr != nil {
		return port.OwnerProvisionResult{}, f.regenErr
	}
	res := f.regenRes
	if res.RawToken == "" {
		res.RawToken = "regenerated-token"
	}
	if res.ExpiresAt.IsZero() {
		res.ExpiresAt = now.Add(72 * time.Hour)
	}
	return res, nil
}

func (f *fakeProvisioner) MarkInvitationSent(_ context.Context, invitationID string, _ time.Time) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, "mark_sent")
	}
	f.sentIDs = append(f.sentIDs, invitationID)
	return f.markSentErr
}

func (f *fakeProvisioner) MarkInvitationFailed(_ context.Context, invitationID, errMsg string, _ time.Time) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, "mark_failed")
	}
	if f.failedInvErrs == nil {
		f.failedInvErrs = make(map[string]string)
	}
	f.failedInvErrs[invitationID] = errMsg
	return f.markFailedErr
}

type fakeMailer struct {
	calls *[]string
	sent  []port.OwnerInvitationEmail
	err   error
}

func (f *fakeMailer) SendOwnerInvitation(_ context.Context, msg port.OwnerInvitationEmail) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, "send_email")
	}
	f.sent = append(f.sent, msg)
	return f.err
}

func actorWithRole(role, providerID string) identity.Principal {
	p := identity.DefaultRolePolicy()
	return p.PrincipalFor(identity.Session{
		UserID:     "actor-1",
		ProviderID: providerID,
		Roles:      []string{role},
	})
}

func newTestService(
	provRepo *fakeProviderRepo,
	tenRepo *fakeTenantRepo,
	metrics *fakeMetricsReader,
	provisioner *fakeProvisioner,
	mailer *fakeMailer,
) *Service {
	tx := &fakeTransactor{
		onBegin:    tenRepo.beginTx,
		onCommit:   tenRepo.commitTx,
		onRollback: tenRepo.rollbackTx,
	}
	svc := NewService(tx, provRepo, tenRepo, metrics, nil, provisioner, nil, mailer)
	fixedNow := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixedNow }
	return svc
}

func TestListPlans(t *testing.T) {
	tenRepo := newFakeTenantRepo()
	svc := newTestService(&fakeProviderRepo{}, tenRepo, &fakeMetricsReader{}, &fakeProvisioner{}, &fakeMailer{})

	plans, err := svc.ListPlans(context.Background(), actorWithRole(identity.RoleProviderHelpdesk, "prov-1"))
	if err != nil {
		t.Fatalf("ListPlans unexpected error: %v", err)
	}
	if len(plans) != 3 {
		t.Fatalf("got %d plans, want 3", len(plans))
	}

	if _, err := svc.ListPlans(context.Background(), actorWithRole(identity.RoleViewer, "prov-1")); !errors.Is(err, identity.ErrPermissionDenied) {
		t.Fatalf("viewer ListPlans got %v, want ErrPermissionDenied", err)
	}
}

func TestListTenantsRBACValidationAndStats(t *testing.T) {
	tenRepo := newFakeTenantRepo()
	tenRepo.tenants["t-1"] = domaintenant.Tenant{
		ID:         "t-1",
		ProviderID: "prov-1",
		Code:       "SAOMAI01",
		Name:       "Ngan hang Sao Mai",
		Status:     domaintenant.StatusActive,
		PlanCode:   domaintenant.PlanSelfService,
	}
	metrics := &fakeMetricsReader{
		stats: map[string]domaintenant.Stats{
			"t-1": {SiteCount: 14},
		},
	}
	svc := newTestService(&fakeProviderRepo{}, tenRepo, metrics, &fakeProvisioner{}, &fakeMailer{})

	// Own provider allowed
	page, err := svc.List(context.Background(), actorWithRole(identity.RoleProviderHelpdesk, "prov-1"), "prov-1", domaintenant.ListFilter{}, port.PageRequest{Limit: 10})
	if err != nil {
		t.Fatalf("List unexpected error: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Stats.SiteCount != 14 {
		t.Fatalf("unexpected page items: %+v", page.Items)
	}

	// Cross-provider denied for provider_admin
	if _, err := svc.List(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-1"), "prov-2", domaintenant.ListFilter{}, port.PageRequest{}); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("cross-provider got %v, want ErrProviderAccessDenied", err)
	}

	// Super admin can access any provider
	if _, err := svc.List(context.Background(), actorWithRole(identity.RoleSuperAdmin, ""), "prov-1", domaintenant.ListFilter{}, port.PageRequest{}); err != nil {
		t.Fatalf("super_admin List got %v", err)
	}

	// Invalid filter rejected
	from := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	badFilters := []domaintenant.ListFilter{
		{Status: domaintenant.Status("deleted")},
		{PlanCode: domaintenant.PlanCode("invalid")},
		{SortBy: "unknown"},
		{SortOrder: "random"},
		{CreatedFrom: &from, CreatedTo: &to},
	}
	for i, f := range badFilters {
		_, err := svc.List(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-1"), "prov-1", f, port.PageRequest{})
		if apperror.CodeOf(err) != apperror.CodeInvalidArgument {
			t.Errorf("bad filter %d: got code %s (%v), want INVALID_ARGUMENT", i, apperror.CodeOf(err), err)
		}
	}
}

func TestCreateTenantLifecycleAndRollback(t *testing.T) {
	provRepo := &fakeProviderRepo{
		items: map[string]domainprovider.Provider{
			"prov-active": {ID: "prov-active", Status: domainprovider.StatusActive},
			"prov-locked": {ID: "prov-locked", Status: domainprovider.StatusLocked},
		},
	}

	t.Run("success commits in FK order and sends invitation", func(t *testing.T) {
		tenRepo := newFakeTenantRepo()
		provisioner := &fakeProvisioner{calls: &tenRepo.calls}
		mailer := &fakeMailer{calls: &tenRepo.calls}
		svc := newTestService(provRepo, tenRepo, &fakeMetricsReader{}, provisioner, mailer)

		ten, err := svc.Create(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-active"), "prov-active", domaintenant.CreateInput{
			Name:       "Ngan hang Sao Mai",
			Code:       "saomai01",
			PlanCode:   domaintenant.PlanSelfService,
			OwnerEmail: "owner@saomai.vn",
		})
		if err != nil {
			t.Fatalf("Create unexpected error: %v", err)
		}
		if ten.Code != "SAOMAI01" || ten.OwnerUserID != "user-owner-1" {
			t.Fatalf("unexpected created tenant: %+v", ten)
		}
		wantOrder := []string{"create_tenant", "provision_owner", "set_owner_user_id", "send_email", "mark_sent"}
		if !slices.Equal(tenRepo.calls, wantOrder) {
			t.Fatalf("call order = %v, want %v", tenRepo.calls, wantOrder)
		}
		if len(mailer.sent) != 1 || mailer.sent[0].ScopeType != identity.ScopeTenant || mailer.sent[0].To != "owner@saomai.vn" {
			t.Fatalf("unexpected mailer payload: %+v", mailer.sent)
		}
	})

	t.Run("mailer failure marks invitation failed without failing create", func(t *testing.T) {
		tenRepo := newFakeTenantRepo()
		provisioner := &fakeProvisioner{calls: &tenRepo.calls}
		mailer := &fakeMailer{calls: &tenRepo.calls, err: errors.New("smtp timeout")}
		svc := newTestService(provRepo, tenRepo, &fakeMetricsReader{}, provisioner, mailer)

		ten, err := svc.Create(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-active"), "prov-active", domaintenant.CreateInput{
			Name:       "Sao Mai",
			Code:       "SAOMAI02",
			PlanCode:   domaintenant.PlanCoManaged,
			OwnerEmail: "owner2@saomai.vn",
		})
		if err != nil {
			t.Fatalf("Create should succeed when mailer fails: %v", err)
		}
		if _, ok := tenRepo.tenants[ten.ID]; !ok {
			t.Fatal("tenant must be persisted")
		}
		if provisioner.failedInvErrs["inv-1"] != "smtp timeout" {
			t.Fatalf("expected invitation failure recorded, got %+v", provisioner.failedInvErrs)
		}
	})

	t.Run("duplicate email rolls back tenant and skips email", func(t *testing.T) {
		tenRepo := newFakeTenantRepo()
		provisioner := &fakeProvisioner{calls: &tenRepo.calls, provisionErr: identity.ErrEmailAlreadyExists}
		mailer := &fakeMailer{calls: &tenRepo.calls}
		svc := newTestService(provRepo, tenRepo, &fakeMetricsReader{}, provisioner, mailer)

		_, err := svc.Create(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-active"), "prov-active", domaintenant.CreateInput{
			Name:       "Sao Mai",
			Code:       "SAOMAI03",
			PlanCode:   domaintenant.PlanFullyManaged,
			OwnerEmail: "dup@saomai.vn",
		})
		if !errors.Is(err, identity.ErrEmailAlreadyExists) {
			t.Fatalf("got %v, want ErrEmailAlreadyExists", err)
		}
		if len(tenRepo.tenants) != 0 {
			t.Fatalf("expected rollback to leave 0 tenants, got %d", len(tenRepo.tenants))
		}
		if len(mailer.sent) != 0 {
			t.Fatal("mailer must not be called on rollback")
		}
	})

	t.Run("locked or missing provider rejected", func(t *testing.T) {
		tenRepo := newFakeTenantRepo()
		svc := newTestService(provRepo, tenRepo, &fakeMetricsReader{}, &fakeProvisioner{}, &fakeMailer{})

		if _, err := svc.Create(context.Background(), actorWithRole(identity.RoleSuperAdmin, ""), "prov-missing", domaintenant.CreateInput{
			Name: "T", Code: "T1", PlanCode: domaintenant.PlanSelfService, OwnerEmail: "a@b.com",
		}); !errors.Is(err, domaintenant.ErrProviderNotFound) {
			t.Fatalf("missing provider got %v, want ErrProviderNotFound", err)
		}

		if _, err := svc.Create(context.Background(), actorWithRole(identity.RoleProviderAdmin, "prov-locked"), "prov-locked", domaintenant.CreateInput{
			Name: "T", Code: "T1", PlanCode: domaintenant.PlanSelfService, OwnerEmail: "a@b.com",
		}); !errors.Is(err, domaintenant.ErrProviderLocked) {
			t.Fatalf("locked provider got %v, want ErrProviderLocked", err)
		}

		if _, err := svc.Create(context.Background(), actorWithRole(identity.RoleProviderHelpdesk, "prov-active"), "prov-active", domaintenant.CreateInput{
			Name: "T", Code: "T1", PlanCode: domaintenant.PlanSelfService, OwnerEmail: "a@b.com",
		}); !errors.Is(err, identity.ErrPermissionDenied) {
			t.Fatalf("helpdesk create got %v, want ErrPermissionDenied", err)
		}
	})
}

func TestUpdateLockUnlockAndResend(t *testing.T) {
	tenRepo := newFakeTenantRepo()
	tenRepo.tenants["t-1"] = domaintenant.Tenant{
		ID:         "t-1",
		ProviderID: "prov-1",
		Code:       "SAOMAI01",
		Name:       "Sao Mai",
		Status:     domaintenant.StatusActive,
		PlanCode:   domaintenant.PlanFullyManaged,
		OwnerEmail: "owner@saomai.vn",
	}
	metrics := &fakeMetricsReader{
		stats: map[string]domaintenant.Stats{"t-1": {SiteCount: 3}},
	}
	provisioner := &fakeProvisioner{
		calls: &tenRepo.calls,
		pendingInv: port.OwnerInvitation{
			ID:         "inv-99",
			UserID:     "user-99",
			ScopeType:  identity.ScopeTenant,
			ProviderID: "prov-1",
			TenantID:   "t-1",
			Email:      "owner@saomai.vn",
			Status:     identity.InvitationFailed,
		},
	}
	mailer := &fakeMailer{calls: &tenRepo.calls}
	provRepo := &fakeProviderRepo{items: map[string]domainprovider.Provider{
		"prov-1": {ID: "prov-1", Status: domainprovider.StatusActive},
	}}
	svc := newTestService(provRepo, tenRepo, metrics, provisioner, mailer)

	admin := actorWithRole(identity.RoleProviderAdmin, "prov-1")
	helpdesk := actorWithRole(identity.RoleProviderHelpdesk, "prov-1")

	// Update
	updated, err := svc.Update(context.Background(), admin, "prov-1", "t-1", domaintenant.UpdateInput{
		Name:        "Ngan hang Sao Mai",
		PlanCode:    domaintenant.PlanCoManaged,
		Description: "Updated",
	})
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if updated.Name != "Ngan hang Sao Mai" || updated.PlanCode != domaintenant.PlanCoManaged || updated.Stats.SiteCount != 3 {
		t.Fatalf("unexpected updated tenant: %+v", updated)
	}

	// Lock RBAC & confirmName
	if _, err := svc.Lock(context.Background(), helpdesk, "prov-1", "t-1", "Ngan hang Sao Mai"); !errors.Is(err, identity.ErrPermissionDenied) {
		t.Fatalf("helpdesk Lock got %v, want ErrPermissionDenied", err)
	}
	if _, err := svc.Lock(context.Background(), admin, "prov-1", "t-1", "wrong name"); !errors.Is(err, domaintenant.ErrConfirmNameMismatch) {
		t.Fatalf("wrong confirmName got %v, want ErrConfirmNameMismatch", err)
	}
	locked, err := svc.Lock(context.Background(), admin, "prov-1", "t-1", "Ngan hang Sao Mai")
	if err != nil || locked.Status != domaintenant.StatusLocked || locked.LockedBy != admin.UserID {
		t.Fatalf("Lock failed: tenant=%+v err=%v", locked, err)
	}
	if _, err := svc.Lock(context.Background(), admin, "prov-1", "t-1", "Ngan hang Sao Mai"); !errors.Is(err, domaintenant.ErrAlreadyLocked) {
		t.Fatalf("double lock got %v, want ErrAlreadyLocked", err)
	}

	// Unlock
	unlocked, err := svc.Unlock(context.Background(), admin, "prov-1", "t-1")
	if err != nil || unlocked.Status != domaintenant.StatusActive || unlocked.LockedAt != nil {
		t.Fatalf("Unlock failed: tenant=%+v err=%v", unlocked, err)
	}
	if _, err := svc.Unlock(context.Background(), admin, "prov-1", "t-1"); !errors.Is(err, domaintenant.ErrNotLocked) {
		t.Fatalf("double unlock got %v, want ErrNotLocked", err)
	}

	// Resend invitation success
	if err := svc.ResendOwnerInvitation(context.Background(), admin, "prov-1", "t-1"); err != nil {
		t.Fatalf("ResendOwnerInvitation failed: %v", err)
	}
	if !slices.Contains(provisioner.sentIDs, "inv-99") {
		t.Fatalf("expected inv-99 marked sent, got %v", provisioner.sentIDs)
	}

	// Resend invitation mailer error -> 503 Unavailable
	mailer.err = errors.New("smtp down")
	err = svc.ResendOwnerInvitation(context.Background(), admin, "prov-1", "t-1")
	if apperror.CodeOf(err) != apperror.CodeUnavailable {
		t.Fatalf("mailer error got code %s (%v), want UNAVAILABLE", apperror.CodeOf(err), err)
	}
	if provisioner.failedInvErrs["inv-99"] != "smtp down" {
		t.Fatalf("expected inv-99 failure recorded, got %+v", provisioner.failedInvErrs)
	}

	// Resend invitation missing invitation -> 404
	mailer.err = nil
	provisioner.pendingInvErr = identity.ErrInvitationNotFound
	if err := svc.ResendOwnerInvitation(context.Background(), admin, "prov-1", "t-1"); !errors.Is(err, identity.ErrInvitationNotFound) {
		t.Fatalf("missing invitation got %v, want ErrInvitationNotFound", err)
	}
}

func TestTenantScopedOwnerDeniedProviderLevelTenantActions(t *testing.T) {
	provRepo := &fakeProviderRepo{
		items: map[string]domainprovider.Provider{
			"prov-1": {ID: "prov-1", Status: domainprovider.StatusActive},
		},
	}
	tenRepo := newFakeTenantRepo()
	tenRepo.tenants["t-1"] = domaintenant.Tenant{
		ID:         "t-1",
		ProviderID: "prov-1",
		Code:       "SAOMAI01",
		Name:       "Sao Mai",
		Status:     domaintenant.StatusActive,
		PlanCode:   domaintenant.PlanSelfService,
		OwnerEmail: "owner@saomai.vn",
	}
	svc := newTestService(provRepo, tenRepo, &fakeMetricsReader{}, &fakeProvisioner{}, &fakeMailer{})

	policy := identity.DefaultRolePolicy()
	tenantOwner := policy.PrincipalFor(identity.Session{
		UserID:     "tenant-owner-1",
		ProviderID: "prov-1",
		TenantID:   "t-1",
		Roles:      []string{identity.RoleOwner},
	})
	providerOwner := policy.PrincipalFor(identity.Session{
		UserID:     "prov-owner-1",
		ProviderID: "prov-1",
		TenantID:   "",
		Roles:      []string{identity.RoleOwner},
	})

	if _, err := svc.ListPlans(context.Background(), tenantOwner); !errors.Is(err, identity.ErrPermissionDenied) {
		t.Fatalf("tenantOwner ListPlans got %v, want ErrPermissionDenied", err)
	}
	if _, err := svc.List(context.Background(), tenantOwner, "prov-1", domaintenant.ListFilter{}, port.PageRequest{}); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner List got %v, want ErrProviderAccessDenied", err)
	}
	if _, err := svc.Get(context.Background(), tenantOwner, "prov-1", "t-1"); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner Get got %v, want ErrProviderAccessDenied", err)
	}
	if _, err := svc.Create(context.Background(), tenantOwner, "prov-1", domaintenant.CreateInput{
		Name: "Other", Code: "OTHER01", PlanCode: domaintenant.PlanSelfService, OwnerEmail: "other@example.com",
	}); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner Create got %v, want ErrProviderAccessDenied", err)
	}
	if _, err := svc.Update(context.Background(), tenantOwner, "prov-1", "t-1", domaintenant.UpdateInput{
		Name: "Hijack", PlanCode: domaintenant.PlanCoManaged,
	}); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner Update got %v, want ErrProviderAccessDenied", err)
	}
	if _, err := svc.Lock(context.Background(), tenantOwner, "prov-1", "t-1", "Sao Mai"); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner Lock got %v, want ErrProviderAccessDenied", err)
	}
	if _, err := svc.Unlock(context.Background(), tenantOwner, "prov-1", "t-1"); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner Unlock got %v, want ErrProviderAccessDenied", err)
	}
	if err := svc.ResendOwnerInvitation(context.Background(), tenantOwner, "prov-1", "t-1"); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("tenantOwner ResendOwnerInvitation got %v, want ErrProviderAccessDenied", err)
	}

	// Provider-level owner (TenantID == "") retains full access within own provider only.
	if plans, err := svc.ListPlans(context.Background(), providerOwner); err != nil || len(plans) != 3 {
		t.Fatalf("providerOwner ListPlans got plans=%d err=%v", len(plans), err)
	}
	if page, err := svc.List(context.Background(), providerOwner, "prov-1", domaintenant.ListFilter{}, port.PageRequest{}); err != nil || len(page.Items) != 1 {
		t.Fatalf("providerOwner List(prov-1) got len=%d err=%v", len(page.Items), err)
	}
	if _, err := svc.List(context.Background(), providerOwner, "prov-2", domaintenant.ListFilter{}, port.PageRequest{}); !errors.Is(err, identity.ErrProviderAccessDenied) {
		t.Fatalf("providerOwner List(prov-2) got %v, want ErrProviderAccessDenied", err)
	}
}
