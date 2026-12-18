package postgres

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"ape-control-plane/internal/application/port"
	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/domain/provider"
	"ape-control-plane/internal/domain/tenant"
	"ape-control-plane/migrations"

	"github.com/google/uuid"
)

func TestResolveTenantSortAndEscapeLike(t *testing.T) {
	cases := []struct {
		sortBy    string
		sortOrder string
		want      string
		wantErr   bool
	}{
		{"", "", "ORDER BY created_at DESC, id ASC", false},
		{"createdAt", "asc", "ORDER BY created_at ASC, id ASC", false},
		{"name", "", "ORDER BY name ASC, id ASC", false},
		{"name", "desc", "ORDER BY name DESC, id ASC", false},
		{"status", "asc", "ORDER BY status ASC, id ASC", false},
		{"planCode", "desc", "ORDER BY plan_code DESC, id ASC", false},
		{"sites", "asc", "", true},
		{"name", "sideways", "", true},
	}
	for _, tc := range cases {
		got, err := resolveTenantSort(tc.sortBy, tc.sortOrder)
		if (err != nil) != tc.wantErr {
			t.Errorf("resolveTenantSort(%q, %q) err = %v, wantErr = %v", tc.sortBy, tc.sortOrder, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveTenantSort(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
		}
	}

	if got := escapeLike(`50%_off\test`); got != `50\%\_off\\test` {
		t.Fatalf("escapeLike = %q", got)
	}
}

func TestTenantRepositoryInvalidUUIDGuards(t *testing.T) {
	repo := NewTenantRepository(nil)
	ctx := context.Background()

	if _, err := repo.ListByProvider(ctx, "not-a-uuid", tenant.ListFilter{}, port.PageRequest{}); apperror.CodeOf(err) != apperror.CodeInvalidArgument {
		t.Fatalf("ListByProvider invalid uuid got %v", err)
	}
	if _, err := repo.GetByID(ctx, "bad", uuid.NewString()); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatalf("GetByID invalid provider uuid got %v", err)
	}
	if _, err := repo.GetByID(ctx, uuid.NewString(), "bad"); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatalf("GetByID invalid tenant uuid got %v", err)
	}
	if err := repo.Update(ctx, tenant.Tenant{ID: "bad", ProviderID: uuid.NewString()}); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatalf("Update invalid uuid got %v", err)
	}
	if err := repo.UpdateStatus(ctx, tenant.Tenant{ID: uuid.NewString(), ProviderID: "bad"}); !errors.Is(err, tenant.ErrNotFound) {
		t.Fatalf("UpdateStatus invalid uuid got %v", err)
	}
}

func TestTenantRepositoryIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool, err := Open(ctx, dbURL, 2)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(pool.Close)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := Migrate(ctx, pool, migrations.FS, log); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := NewTenantRepository(pool)
	tx := NewTransactor(pool)
	prov := NewUserProvisioner(pool)

	plans, err := repo.ListPlans(ctx)
	if err != nil || len(plans) != 3 {
		t.Fatalf("ListPlans got %v (len=%d)", err, len(plans))
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	ten, err := tenant.NewTenant(provider.InternalProviderID, tenant.CreateInput{
		Name:       "Integration Tenant",
		Code:       "INTTEN" + strings.ToUpper(uuid.NewString()[:6]),
		PlanCode:   tenant.PlanSelfService,
		OwnerEmail: "owner-" + uuid.NewString() + "@example.com",
		Contact:    tenant.Contact{Name: "Tester", Email: "contact@example.com", Phone: "0900"},
	}, now)
	if err != nil {
		t.Fatalf("NewTenant: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		for _, stmt := range []string{
			`UPDATE tenants SET owner_user_id = NULL WHERE id = $1`,
			`DELETE FROM owner_invitations WHERE tenant_id = $1`,
			`DELETE FROM users WHERE tenant_id = $1`,
			`DELETE FROM tenants WHERE id = $1`,
		} {
			if _, err := pool.Exec(cleanupCtx, stmt, ten.ID); err != nil {
				t.Errorf("cleanup %s: %v", stmt, err)
			}
		}
	})

	err = tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := repo.Create(txCtx, ten); err != nil {
			return err
		}
		res, err := prov.ProvisionOwner(txCtx, port.OwnerProvisionRequest{
			Email:      ten.OwnerEmail,
			ScopeType:  identity.ScopeTenant,
			ProviderID: ten.ProviderID,
			TenantID:   ten.ID,
		}, now)
		if err != nil {
			return err
		}
		ten.OwnerUserID = res.UserID
		return repo.SetOwnerUserID(txCtx, ten.ProviderID, ten.ID, res.UserID)
	})
	if err != nil {
		t.Fatalf("WithinTx create tenant: %v", err)
	}

	got, err := repo.GetByID(ctx, ten.ProviderID, ten.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.OwnerUserID != ten.OwnerUserID || got.Code != ten.Code {
		t.Fatalf("GetByID mismatch: got %+v, want %+v", got, ten)
	}

	page, err := repo.ListByProvider(ctx, ten.ProviderID, tenant.ListFilter{Search: ten.Code}, port.PageRequest{Limit: 10})
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("ListByProvider got page=%+v err=%v", page, err)
	}

	if err := got.Update(tenant.UpdateInput{Name: "Integration Tenant 2", PlanCode: tenant.PlanCoManaged}, now.Add(time.Minute)); err != nil {
		t.Fatalf("domain Update: %v", err)
	}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("repo Update: %v", err)
	}

	if err := got.Lock(ten.OwnerUserID, "Integration Tenant 2", now.Add(2*time.Minute)); err != nil {
		t.Fatalf("domain Lock: %v", err)
	}
	if err := repo.UpdateStatus(ctx, got); err != nil {
		t.Fatalf("repo UpdateStatus: %v", err)
	}

	inv, err := prov.GetPendingOwnerInvitation(ctx, identity.ScopeTenant, ten.ProviderID, ten.ID)
	if err != nil || inv.Email != ten.OwnerEmail {
		t.Fatalf("GetPendingOwnerInvitation got %+v err=%v", inv, err)
	}
}
