package provider

import (
	"context"
	"errors"
	"testing"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	domainprovider "ape-control-plane/internal/domain/provider"
)

type fakeTransactor struct {
	rollback func()
}

func (f *fakeTransactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if err := fn(ctx); err != nil {
		if f.rollback != nil {
			f.rollback()
		}
		return err
	}
	return nil
}

type fakeProviderRepo struct {
	items        map[string]domainprovider.Provider
	createErr    error
	setOwnerErr  error
	updateErr    error
	statusErr    error
	calls        []string
	lastFilter   domainprovider.ListFilter
	lastPage     port.PageRequest
	createdOrder []string
}

func newFakeProviderRepo() *fakeProviderRepo {
	return &fakeProviderRepo{items: make(map[string]domainprovider.Provider)}
}

func (f *fakeProviderRepo) List(_ context.Context, filter domainprovider.ListFilter, page port.PageRequest) (port.Page[domainprovider.Provider], error) {
	f.calls = append(f.calls, "List")
	f.lastFilter = filter
	f.lastPage = page
	out := make([]domainprovider.Provider, 0, len(f.items))
	for _, p := range f.items {
		out = append(out, p)
	}
	return port.Page[domainprovider.Provider]{Items: out, Total: len(out), PageRequest: page}, nil
}

func (f *fakeProviderRepo) GetByID(_ context.Context, id string) (domainprovider.Provider, error) {
	p, ok := f.items[id]
	if !ok {
		return domainprovider.Provider{}, domainprovider.ErrNotFound
	}
	return p, nil
}

func (f *fakeProviderRepo) GetByIDForUpdate(ctx context.Context, id string) (domainprovider.Provider, error) {
	return f.GetByID(ctx, id)
}

func (f *fakeProviderRepo) Create(_ context.Context, p domainprovider.Provider) error {
	f.createdOrder = append(f.createdOrder, "providers.Create")
	if f.createErr != nil {
		return f.createErr
	}
	f.items[p.ID] = p
	return nil
}

func (f *fakeProviderRepo) SetOwnerUserID(_ context.Context, providerID, ownerUserID string) error {
	f.createdOrder = append(f.createdOrder, "providers.SetOwnerUserID")
	if f.setOwnerErr != nil {
		return f.setOwnerErr
	}
	p, ok := f.items[providerID]
	if !ok {
		return domainprovider.ErrNotFound
	}
	p.OwnerUserID = ownerUserID
	f.items[providerID] = p
	return nil
}

func (f *fakeProviderRepo) Update(_ context.Context, p domainprovider.Provider) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.items[p.ID] = p
	return nil
}

func (f *fakeProviderRepo) UpdateStatus(_ context.Context, p domainprovider.Provider) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	f.items[p.ID] = p
	return nil
}

func (f *fakeProviderRepo) SoftDelete(_ context.Context, _, _ string, _ time.Time) error {
	return nil
}

type fakeMetricsReader struct {
	stats map[string]domainprovider.Stats
}

func (f *fakeMetricsReader) GetProviderStats(_ context.Context, ids []string) (map[string]domainprovider.Stats, error) {
	out := make(map[string]domainprovider.Stats, len(ids))
	for _, id := range ids {
		if st, ok := f.stats[id]; ok {
			out[id] = st
		}
	}
	return out, nil
}

type fakeProvisioner struct {
	createdOrder    []string
	provisionErr    error
	pendingInv      port.OwnerInvitation
	pendingErr      error
	regenErr        error
	markSentCount   int
	markFailedCount int
	lastFailedErr   string
}

func (f *fakeProvisioner) ProvisionOwner(_ context.Context, req port.OwnerProvisionRequest, now time.Time) (port.OwnerProvisionResult, error) {
	f.createdOrder = append(f.createdOrder, "provisioner.ProvisionOwner")
	if f.provisionErr != nil {
		return port.OwnerProvisionResult{}, f.provisionErr
	}
	return port.OwnerProvisionResult{
		UserID:       "user-owner-1",
		InvitationID: "inv-1",
		RawToken:     "raw-token-123",
		ExpiresAt:    now.Add(72 * time.Hour),
	}, nil
}

func (f *fakeProvisioner) GetPendingOwnerInvitation(_ context.Context, _ identity.ScopeType, _, _ string) (port.OwnerInvitation, error) {
	if f.pendingErr != nil {
		return port.OwnerInvitation{}, f.pendingErr
	}
	return f.pendingInv, nil
}

func (f *fakeProvisioner) RegenerateInvitationToken(_ context.Context, invID string, now time.Time) (port.OwnerProvisionResult, error) {
	if f.regenErr != nil {
		return port.OwnerProvisionResult{}, f.regenErr
	}
	return port.OwnerProvisionResult{
		UserID:       "user-owner-1",
		InvitationID: invID,
		RawToken:     "new-token-456",
		ExpiresAt:    now.Add(72 * time.Hour),
	}, nil
}

func (f *fakeProvisioner) MarkInvitationSent(_ context.Context, _ string, _ time.Time) error {
	f.markSentCount++
	return nil
}

func (f *fakeProvisioner) MarkInvitationFailed(_ context.Context, _, errMsg string, _ time.Time) error {
	f.markFailedCount++
	f.lastFailedErr = errMsg
	return nil
}

type fakeMailer struct {
	sent []port.OwnerInvitationEmail
	err  error
}

func (f *fakeMailer) SendOwnerInvitation(_ context.Context, msg port.OwnerInvitationEmail) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, msg)
	return nil
}

func superAdminPrincipal() identity.Principal {
	return identity.DefaultRolePolicy().PrincipalFor(identity.Session{
		UserID: "sys-owner-1",
		Roles:  []string{identity.RoleSuperAdmin},
	})
}

func nocPrincipal() identity.Principal {
	return identity.DefaultRolePolicy().PrincipalFor(identity.Session{
		UserID: "noc-1",
		Roles:  []string{identity.RoleNOCOperator},
	})
}

func providerAdminPrincipal() identity.Principal {
	return identity.DefaultRolePolicy().PrincipalFor(identity.Session{
		UserID:     "prov-admin-1",
		ProviderID: "prov-1",
		Roles:      []string{identity.RoleProviderAdmin},
	})
}

func providerOwnerPrincipal() identity.Principal {
	return identity.DefaultRolePolicy().PrincipalFor(identity.Session{
		UserID:     "prov-owner-1",
		ProviderID: "prov-1",
		Roles:      []string{identity.RoleOwner},
	})
}

func tenantOwnerPrincipal() identity.Principal {
	return identity.DefaultRolePolicy().PrincipalFor(identity.Session{
		UserID:     "ten-owner-1",
		ProviderID: "prov-1",
		TenantID:   "ten-1",
		Roles:      []string{identity.RoleOwner},
	})
}

func TestListProvidersRBACValidationAndStats(t *testing.T) {
	repo := newFakeProviderRepo()
	repo.items["prov-1"] = domainprovider.Provider{ID: "prov-1", Code: "ALPHA01", Name: "Alpha", Status: domainprovider.StatusActive}
	metrics := &fakeMetricsReader{
		stats: map[string]domainprovider.Stats{
			"prov-1": {TenantCount: 4, License: domainprovider.LicenseSummary{State: domainprovider.LicenseValid}},
		},
	}
	svc := NewService(&fakeTransactor{}, repo, metrics, nil, &fakeProvisioner{}, nil, &fakeMailer{})
	ctx := context.Background()

	// Super admin & NOC operator allowed
	for _, actor := range []identity.Principal{superAdminPrincipal(), nocPrincipal()} {
		page, err := svc.List(ctx, actor, domainprovider.ListFilter{SortBy: "name", SortOrder: "asc"}, port.PageRequest{Limit: 10})
		if err != nil {
			t.Fatalf("expected actor %+v to list providers, got %v", actor.Roles, err)
		}
		if len(page.Items) != 1 || page.Items[0].Stats.TenantCount != 4 {
			t.Fatalf("unexpected enriched list result: %+v", page)
		}
	}

	// Provider-scoped and tenant-scoped principals (including RoleOwner with PermAll) must be denied
	for _, denied := range []identity.Principal{providerAdminPrincipal(), providerOwnerPrincipal(), tenantOwnerPrincipal()} {
		if _, err := svc.List(ctx, denied, domainprovider.ListFilter{}, port.PageRequest{}); !errors.Is(err, identity.ErrPermissionDenied) {
			t.Errorf("expected ErrPermissionDenied for %+v, got %v", denied.Roles, err)
		}
	}

	// Invalid filter rejected
	if _, err := svc.List(ctx, superAdminPrincipal(), domainprovider.ListFilter{SortBy: "unknown"}, port.PageRequest{}); apperror.CodeOf(err) != apperror.CodeInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT for bad sortBy, got %v", err)
	}
	from := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	to := from.Add(-time.Hour)
	if _, err := svc.List(ctx, superAdminPrincipal(), domainprovider.ListFilter{CreatedFrom: &from, CreatedTo: &to}, port.PageRequest{}); apperror.CodeOf(err) != apperror.CodeInvalidArgument {
		t.Fatalf("expected INVALID_ARGUMENT when createdFrom > createdTo, got %v", err)
	}
}

func TestGetProviderRBACAndNotFound(t *testing.T) {
	repo := newFakeProviderRepo()
	repo.items["prov-1"] = domainprovider.Provider{ID: "prov-1", Name: "Alpha"}
	metrics := &fakeMetricsReader{stats: map[string]domainprovider.Stats{"prov-1": {TenantCount: 7}}}
	svc := NewService(&fakeTransactor{}, repo, metrics, nil, &fakeProvisioner{}, nil, &fakeMailer{})
	ctx := context.Background()

	got, err := svc.Get(ctx, nocPrincipal(), "prov-1")
	if err != nil || got.Stats.TenantCount != 7 {
		t.Fatalf("Get failed: got=%+v err=%v", got, err)
	}
	if _, err := svc.Get(ctx, superAdminPrincipal(), "missing"); !errors.Is(err, domainprovider.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if _, err := svc.Get(ctx, providerOwnerPrincipal(), "prov-1"); !errors.Is(err, identity.ErrPermissionDenied) {
		t.Fatalf("expected ErrPermissionDenied for provider owner, got %v", err)
	}
}

func TestCreateProviderLifecycleAndRollback(t *testing.T) {
	ctx := context.Background()
	fixedNow := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)

	t.Run("success creates provider and owner in FK order then sends invitation", func(t *testing.T) {
		repo := newFakeProviderRepo()
		prov := &fakeProvisioner{}
		mailer := &fakeMailer{}
		svc := NewService(&fakeTransactor{}, repo, nil, nil, prov, nil, mailer)
		svc.now = func() time.Time { return fixedNow }

		created, err := svc.Create(ctx, superAdminPrincipal(), domainprovider.CreateInput{
			Name:       "Alpha Network",
			Code:       "alpha01",
			OwnerEmail: "owner@alpha.com",
		})
		if err != nil {
			t.Fatalf("Create failed: %v", err)
		}
		if created.Code != "ALPHA01" || created.OwnerUserID != "user-owner-1" || created.Stats.License.State != domainprovider.LicenseNone {
			t.Fatalf("unexpected created provider: %+v", created)
		}
		if len(repo.createdOrder) != 2 || repo.createdOrder[0] != "providers.Create" || repo.createdOrder[1] != "providers.SetOwnerUserID" {
			t.Fatalf("unexpected repo call order: %v", repo.createdOrder)
		}
		if len(prov.createdOrder) != 1 || prov.createdOrder[0] != "provisioner.ProvisionOwner" {
			t.Fatalf("unexpected provisioner call order: %v", prov.createdOrder)
		}
		if len(mailer.sent) != 1 || mailer.sent[0].ScopeType != identity.ScopeProvider || prov.markSentCount != 1 {
			t.Fatalf("invitation was not sent/marked properly: sent=%d marked=%d", len(mailer.sent), prov.markSentCount)
		}
	})

	t.Run("mailer failure marks failed without failing create", func(t *testing.T) {
		repo := newFakeProviderRepo()
		prov := &fakeProvisioner{}
		mailer := &fakeMailer{err: errors.New("smtp timeout")}
		svc := NewService(&fakeTransactor{}, repo, nil, nil, prov, nil, mailer)

		created, err := svc.Create(ctx, superAdminPrincipal(), domainprovider.CreateInput{
			Name:       "Beta Network",
			Code:       "BETA01",
			OwnerEmail: "owner@beta.com",
		})
		if err != nil {
			t.Fatalf("expected create to succeed despite mailer error, got %v", err)
		}
		if created.ID == "" || prov.markFailedCount != 1 || prov.lastFailedErr != "smtp timeout" {
			t.Fatalf("expected MarkInvitationFailed, got count=%d err=%q", prov.markFailedCount, prov.lastFailedErr)
		}
	})

	t.Run("duplicate email rolls back provider and skips email", func(t *testing.T) {
		repo := newFakeProviderRepo()
		rolledBack := false
		tx := &fakeTransactor{rollback: func() {
			rolledBack = true
			repo.items = make(map[string]domainprovider.Provider)
		}}
		prov := &fakeProvisioner{provisionErr: identity.ErrEmailAlreadyExists}
		mailer := &fakeMailer{}
		svc := NewService(tx, repo, nil, nil, prov, nil, mailer)

		_, err := svc.Create(ctx, superAdminPrincipal(), domainprovider.CreateInput{
			Name:       "Gamma",
			Code:       "GAMMA01",
			OwnerEmail: "dup@alpha.com",
		})
		if !errors.Is(err, identity.ErrEmailAlreadyExists) {
			t.Fatalf("expected ErrEmailAlreadyExists, got %v", err)
		}
		if !rolledBack || len(repo.items) != 0 || len(mailer.sent) != 0 {
			t.Fatalf("expected rollback and no email sent")
		}
	})

	t.Run("noc operator and provider owner denied write", func(t *testing.T) {
		svc := NewService(&fakeTransactor{}, newFakeProviderRepo(), nil, nil, &fakeProvisioner{}, nil, &fakeMailer{})
		for _, denied := range []identity.Principal{nocPrincipal(), providerOwnerPrincipal(), tenantOwnerPrincipal()} {
			_, err := svc.Create(ctx, denied, domainprovider.CreateInput{Name: "X", Code: "X1", OwnerEmail: "x@y.com"})
			if !errors.Is(err, identity.ErrPermissionDenied) {
				t.Errorf("expected ErrPermissionDenied for %+v, got %v", denied.Roles, err)
			}
		}
	})
}

func TestUpdateLockUnlockAndResend(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	repo := newFakeProviderRepo()
	repo.items["prov-1"] = domainprovider.Provider{
		ID:         "prov-1",
		Code:       "ALPHA01",
		Name:       "Alpha Network",
		Status:     domainprovider.StatusActive,
		OwnerEmail: "owner@alpha.com",
	}
	repo.items[domainprovider.InternalProviderID] = domainprovider.Provider{
		ID:         domainprovider.InternalProviderID,
		Code:       "INTERNAL",
		Name:       "Operator Internal",
		Status:     domainprovider.StatusActive,
		IsInternal: true,
	}
	prov := &fakeProvisioner{
		pendingInv: port.OwnerInvitation{ID: "inv-1", Email: "owner@alpha.com", ScopeType: identity.ScopeProvider},
	}
	mailer := &fakeMailer{}
	svc := NewService(&fakeTransactor{}, repo, &fakeMetricsReader{}, nil, prov, nil, mailer)
	svc.now = func() time.Time { return now }

	// Update
	updated, err := svc.Update(ctx, superAdminPrincipal(), "prov-1", domainprovider.UpdateInput{
		Name:    "Alpha Network Updated",
		Address: "285 CMT8",
	})
	if err != nil || updated.Name != "Alpha Network Updated" || updated.Code != "ALPHA01" {
		t.Fatalf("Update failed: got=%+v err=%v", updated, err)
	}

	// Lock Operator Internal blocked
	if _, err := svc.Lock(ctx, superAdminPrincipal(), domainprovider.InternalProviderID, "Operator Internal"); !errors.Is(err, domainprovider.ErrInternalProtected) {
		t.Fatalf("expected ErrInternalProtected, got %v", err)
	}

	// Lock wrong confirmName rejected
	if _, err := svc.Lock(ctx, superAdminPrincipal(), "prov-1", "alpha network updated"); !errors.Is(err, domainprovider.ErrConfirmNameMismatch) {
		t.Fatalf("expected ErrConfirmNameMismatch, got %v", err)
	}

	// Lock & Unlock
	locked, err := svc.Lock(ctx, superAdminPrincipal(), "prov-1", "Alpha Network Updated")
	if err != nil || locked.Status != domainprovider.StatusLocked {
		t.Fatalf("Lock failed: got=%+v err=%v", locked, err)
	}
	unlocked, err := svc.Unlock(ctx, superAdminPrincipal(), "prov-1")
	if err != nil || unlocked.Status != domainprovider.StatusActive {
		t.Fatalf("Unlock failed: got=%+v err=%v", unlocked, err)
	}

	// NOC operator cannot lock or unlock
	if _, err := svc.Lock(ctx, nocPrincipal(), "prov-1", "Alpha Network Updated"); !errors.Is(err, identity.ErrPermissionDenied) {
		t.Fatalf("NOC Lock should be denied, got %v", err)
	}

	// Resend invitation success
	if err := svc.ResendOwnerInvitation(ctx, superAdminPrincipal(), "prov-1"); err != nil {
		t.Fatalf("ResendOwnerInvitation failed: %v", err)
	}
	if prov.markSentCount != 1 || len(mailer.sent) != 1 || mailer.sent[0].Token != "new-token-456" {
		t.Fatalf("unexpected resend result: sent=%d marked=%d", len(mailer.sent), prov.markSentCount)
	}

	// Resend invitation mailer error -> CodeUnavailable + MarkInvitationFailed
	mailer.err = errors.New("smtp down")
	if err := svc.ResendOwnerInvitation(ctx, superAdminPrincipal(), "prov-1"); apperror.CodeOf(err) != apperror.CodeUnavailable || prov.markFailedCount != 1 {
		t.Fatalf("expected CodeUnavailable and MarkInvitationFailed, got err=%v failedCount=%d", err, prov.markFailedCount)
	}
}
