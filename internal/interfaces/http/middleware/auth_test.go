package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/infrastructure/security"
	"ape-control-plane/internal/interfaces/http/middleware"
)

func TestRequireAuth(t *testing.T) {
	secret := strings.Repeat("s", 32)
	policy := identity.DefaultRolePolicy()
	tokens := security.NewJWTService(secret, "test", time.Hour, policy)
	issue := func(s *security.JWTService) string {
		raw, err := s.Issue(identity.Session{UserID: "user-1", TenantID: "t1", Roles: []string{identity.RoleViewer}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	valid := issue(tokens)

	handler := middleware.RequireAuth(tokens)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := middleware.Principal(r)
		if !p.Has(identity.PermDevicesRead) || p.Has(identity.PermUsersManage) || !p.CanAccessTenant("t1") || p.CanAccessTenant("t2") {
			t.Errorf("wrong permissions for a viewer: %+v", p)
		}
		_, _ = w.Write([]byte(p.UserID))
	}))

	cases := map[string]struct {
		header string
		want   int
	}{
		"valid token":     {"Bearer " + valid, http.StatusOK},
		"no header":       {"", http.StatusUnauthorized},
		"no prefix":       {valid, http.StatusUnauthorized},
		"lowercase":       {"bearer " + valid, http.StatusUnauthorized},
		"other secret":    {"Bearer " + issue(security.NewJWTService(strings.Repeat("x", 32), "test", time.Hour, policy)), http.StatusUnauthorized},
		"other issuer":    {"Bearer " + issue(security.NewJWTService(secret, "other", time.Hour, policy)), http.StatusUnauthorized},
		"expired":         {"Bearer " + issue(security.NewJWTService(secret, "test", -time.Minute, policy)), http.StatusUnauthorized},
		"not a token":     {"Bearer abc", http.StatusUnauthorized},
		"unsigned (none)": {"Bearer eyJhbGciOiJub25lIn0.eyJzdWIiOiJ1In0.", http.StatusUnauthorized},
	}
	for name, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", tc.header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got status %d, want %d", name, rec.Code, tc.want)
		}
		if tc.want == http.StatusOK && rec.Body.String() != "user-1" {
			t.Errorf("%s: got principal %q", name, rec.Body.String())
		}
	}
}
