package identity

import "ape-control-plane/internal/domain/apperror"

var (
	ErrInvalidToken       = apperror.New(apperror.CodeUnauthenticated, "invalid or expired token")
	ErrRoleGrantDenied    = apperror.New(apperror.CodePermissionDenied, "cannot grant a role with more permissions than your own")
	ErrPermissionDenied   = apperror.New(apperror.CodePermissionDenied, "permission denied")
	ErrTenantAccessDenied = apperror.New(apperror.CodePermissionDenied, "tenant access denied")
)
