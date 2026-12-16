package identity

import "ape-control-plane/internal/domain/apperror"

var (
	ErrInvalidToken         = apperror.New(apperror.CodeUnauthenticated, "invalid or expired token")
	ErrRoleGrantDenied      = apperror.New(apperror.CodePermissionDenied, "cannot grant a role with more permissions than your own")
	ErrPermissionDenied     = apperror.New(apperror.CodePermissionDenied, "permission denied")
	ErrProviderAccessDenied = apperror.New(apperror.CodePermissionDenied, "provider access denied")
	ErrTenantAccessDenied   = apperror.New(apperror.CodePermissionDenied, "tenant access denied")
	ErrEmailAlreadyExists   = apperror.New(apperror.CodeConflict, "email already exists")
	ErrInvitationNotFound   = apperror.New(apperror.CodeNotFound, "pending owner invitation not found")
	ErrInvalidPassword      = apperror.Invalid("password", "invalid password")
)
