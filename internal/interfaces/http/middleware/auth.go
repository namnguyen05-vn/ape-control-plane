package middleware

import (
	"context"
	"net/http"
	"strings"

	"ape-control-plane/internal/domain/identity"
	"ape-control-plane/internal/interfaces/http/httpx"
)

const bearerPrefix = "Bearer "

// TokenVerifier verifies access tokens (implemented by infrastructure/security).
type TokenVerifier interface {
	Verify(raw string) (identity.Principal, error)
}

type principalKey struct{}

// RequireAuth rejects requests without a valid bearer token and stores the
// principal in the request context.
func RequireAuth(v TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), bearerPrefix)
			if !ok {
				httpx.Error(w, r, identity.ErrInvalidToken)
				return
			}
			principal, err := v.Verify(raw)
			if err != nil {
				httpx.Error(w, r, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
		})
	}
}

// Principal returns the authenticated actor. Only valid behind RequireAuth.
func Principal(r *http.Request) identity.Principal {
	p, _ := r.Context().Value(principalKey{}).(identity.Principal)
	return p
}
