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
	"ape-control-plane/migrations"

	"github.com/google/uuid"
)

func TestResolveProviderSortAndWhereClause(t *testing.T) {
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
		{"tenants", "asc", "", true},
		{"name", "sideways", "", true},
	}
	for _, tc := range cases {
		got, err := resolveProviderSort(tc.sortBy, tc.sortOrder)
		if (err != nil) != tc.wantErr {
			t.Errorf("resolveProviderSort(%q, %q) err = %v, wantErr = %v", tc.sortBy, tc.sortOrder, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("resolveProviderSort(%q, %q) = %q, want %q", tc.sortBy, tc.sortOrder, got, tc.want)
		}
	}

	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 17, 23, 59, 59, 0, time.UTC)
	where, args := buildProviderWhereClause(provider.ListFilter{
		Search:      "50%_alpha",
		Status:      provider.StatusActive,
		CreatedFrom: &from,
		CreatedTo:   &to,
	})
	if !strings.Contains(where, "deleted_at IS NULL") || !strings.Contains(where, "ILIKE $1") || len(args) != 4 {
		t.Fatalf("unexpected where=%q args=%v", where, args)
	}
	if args[0] != `%50\%\_alpha%` {
		t.Fatalf("expected escaped LIKE arg, got %v", args[0])
	}
}

func TestProviderRepositoryInvalidUUIDGuards(t *testing.T) {
	repo := NewProviderRepository(nil)
	ctx := context.Background()

	if _, err := repo.GetByID(ctx, "not-a-uuid"); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("GetByID invalid uuid got %v", err)
	}
	if err := repo.Create(ctx, provider.Provider{ID: "bad"}); apperror.CodeOf(err) != apperror.CodeInvalidArgument {
		t.Fatalf("Create invalid uuid got %v", err)
	}
	if err := repo.SetOwnerUserID(ctx, "bad", uuid.NewString()); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("SetOwnerUserID invalid provider uuid got %v", err)
	}
	if err := repo.SetOwnerUserID(ctx, uuid.NewString(), "bad"); apperror.CodeOf(err) != apperror.CodeInvalidArgument {
		t.Fatalf("SetOwnerUserID invalid user uuid got %v", err)
	}
	if err := repo.Update(ctx, provider.Provider{ID: "bad"}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("Update invalid uuid got %v", err)
	}
	if err := repo.UpdateStatus(ctx, provider.Provider{ID: "bad"}); !errors.Is(err, provider.ErrNotFound) {
		t.Fatalf("UpdateStatus invalid uuid got %v", err)
	}
}

func TestProviderRepositoryIntegration(t *testing.T) {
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

	repo := NewProviderRepository(pool)
	tx := NewTransactor(pool)
	prov := NewUserProvisioner(pool)

	now := time.Now().UTC().Truncate(time.Microsecond)
	p, err := provider.NewProvider(provider.CreateInput{
		Name:       "Integration Provider",
		Code:       "INTPROV" + strings.ToUpper(uuid.NewString()[:6]),
		OwnerEmail: "owner-" + uuid.NewString() + "@example.com",
		Contact:    provider.Contact{Name: "Tester", Email: "contact@example.com", Phone: "0900"},
		Address:    "HCMC",
	}, now)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		for _, stmt := range []string{
			`UPDATE providers SET owner_user_id = NULL WHERE id = $1`,
			`DELETE FROM owner_invitations WHERE provider_id = $1`,
			`DELETE FROM users WHERE provider_id = $1`,
			`DELETE FROM providers WHERE id = $1`,
		} {
			if _, err := pool.Exec(cleanupCtx, stmt, p.ID); err != nil {
				t.Errorf("cleanup %s: %v", stmt, err)
			}
		}
	})

	err = tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := repo.Create(txCtx, p); err != nil {
			return err
		}
		res, err := prov.ProvisionOwner(txCtx, port.OwnerProvisionRequest{
			Email:      p.OwnerEmail,
			ScopeType:  identity.ScopeProvider,
			ProviderID: p.ID,
		}, now)
		if err != nil {
			return err
		}
		p.OwnerUserID = res.UserID
		return repo.SetOwnerUserID(txCtx, p.ID, res.UserID)
	})
	if err != nil {
		t.Fatalf("WithinTx create provider: %v", err)
	}

	got, err := repo.GetByID(ctx, p.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.OwnerUserID != p.OwnerUserID || got.Code != p.Code || !got.UpdatedAt.Equal(got.CreatedAt) {
		t.Fatalf("GetByID mismatch: got %+v, want %+v", got, p)
	}

	page, err := repo.List(ctx, provider.ListFilter{Search: p.Code}, port.PageRequest{Limit: 10})
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("List got page=%+v err=%v", page, err)
	}

	if err := got.Update(provider.UpdateInput{Name: "Integration Provider 2", Address: "Hanoi"}, now.Add(time.Minute)); err != nil {
		t.Fatalf("domain Update: %v", err)
	}
	if err := repo.Update(ctx, got); err != nil {
		t.Fatalf("repo Update: %v", err)
	}

	if err := got.Lock(p.OwnerUserID, "Integration Provider 2", now.Add(2*time.Minute)); err != nil {
		t.Fatalf("domain Lock: %v", err)
	}
	if err := repo.UpdateStatus(ctx, got); err != nil {
		t.Fatalf("repo UpdateStatus: %v", err)
	}

	inv, err := prov.GetPendingOwnerInvitation(ctx, identity.ScopeProvider, p.ID, "")
	if err != nil || inv.Email != p.OwnerEmail {
		t.Fatalf("GetPendingOwnerInvitation got %+v err=%v", inv, err)
	}
}
