package e2e

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"ape-control-plane/internal/bootstrap"
	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/infrastructure/config"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func newOrgContainer(t *testing.T) *bootstrap.Container {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	cfg := config.Config{
		Env:      config.EnvDevelopment,
		Database: config.Database{URL: url, MaxConns: 4, AutoMigrate: true},
		Auth:     config.Auth{JWTSecret: strings.Repeat("s", 32), JWTIssuer: "test", TokenTTL: time.Hour},
	}
	c, err := bootstrap.NewContainer(t.Context(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// Each test owns its provider and actor. No fixture depends on production seed data.
type orgFixture struct {
	t                    *testing.T
	db                   *pgx.Conn
	handler              http.Handler
	token, actor, parent string
}

const deleteBody = `{"password":"TestOnly1!"}`

func newOrgFixture(t *testing.T) *orgFixture {
	t.Helper()
	c := newOrgContainer(t)
	db, err := pgx.Connect(t.Context(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(context.Background()) })
	f := &orgFixture{t: t, db: db, handler: bootstrap.NewAPIHandler(c), actor: uuid.NewString()}
	hash, err := bcrypt.GenerateFromPassword([]byte("TestOnly1!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f.exec("INSERT INTO users(id,email,password_hash) VALUES ($1,$2,$3)", f.actor, f.actor+"@example.org", string(hash))
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), "DELETE FROM users WHERE id=$1", f.actor) })
	f.token, err = c.Tokens.Issue(identity.Session{UserID: f.actor, Roles: []string{identity.RoleSuperAdmin}})
	if err != nil {
		t.Fatal(err)
	}
	f.parent = f.addProvider()
	return f
}

func (f *orgFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *orgFixture) addProvider() string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec("INSERT INTO providers(id,code,name,owner_email) VALUES ($1,$2,'My Provider','p@example.org')", id, strings.ToUpper(strings.ReplaceAll(id, "-", "")))
	f.t.Cleanup(func() {
		ctx := context.Background()
		_, _ = f.db.Exec(ctx, "DELETE FROM tenants WHERE provider_id=$1", id)
		_, _ = f.db.Exec(ctx, "DELETE FROM providers WHERE id=$1", id)
	})
	return id
}

func (f *orgFixture) addTenant(parent, code, status string) string {
	f.t.Helper()
	id := uuid.NewString()
	f.exec(`INSERT INTO tenants(id,provider_id,code,name,status,plan_code,owner_email)
 VALUES ($1,$2,$3,'My Tenant',$4,'self_service','t@example.org')`, id, parent, code, status)
	return id
}

func (f *orgFixture) request(method, path, body string, want int) {
	f.t.Helper()
	req := httptest.NewRequest(method, "/api/v1/providers/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.token)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != want {
		f.t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
}

func (f *orgFixture) check(query string, args ...any) {
	f.t.Helper()
	var ok bool
	if err := f.db.QueryRow(f.t.Context(), query, args...).Scan(&ok); err != nil {
		f.t.Fatal(err)
	}
	if !ok {
		f.t.Fatalf("unexpected row state: %s", query)
	}
}
