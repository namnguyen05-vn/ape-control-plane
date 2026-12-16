// Package tenant holds the Tenant aggregate, permission plans, and domain errors.
// It performs no I/O.
package tenant

import "ape-control-plane/internal/domain/apperror"

// Sentinel errors returned by tenant domain operations and repositories.
var (
	ErrNotFound            = apperror.New(apperror.CodeNotFound, "tenant not found")
	ErrProviderNotFound    = apperror.New(apperror.CodeNotFound, "provider not found")
	ErrProviderLocked      = apperror.New(apperror.CodeConflict, "cannot create tenant under a locked provider")
	ErrCodeAlreadyExists   = apperror.Invalid("code", "tenant code already exists in this provider")
	ErrAlreadyLocked       = apperror.New(apperror.CodeConflict, "tenant is already locked")
	ErrNotLocked           = apperror.New(apperror.CodeConflict, "tenant is not locked")
	ErrConfirmNameMismatch = apperror.Invalid("confirmName", "confirmation name does not match tenant name")
	ErrHasDependencies     = apperror.New(apperror.CodeConflict, "tenant cannot be deleted while it still has linked resources")
	ErrPlanInvalid         = apperror.Invalid("planCode", "planCode must be one of fully_managed, co_managed, self_service")
	ErrNameRequired        = apperror.Invalid("name", "tenant name is required")
	ErrCodeRequired        = apperror.Invalid("code", "tenant code is required")
	ErrCodeInvalid         = apperror.Invalid("code", "tenant code must contain only uppercase A-Z and 0-9 (max 64 characters)")
	ErrOwnerEmailRequired  = apperror.Invalid("ownerEmail", "owner account email is required")
	ErrEmailInvalid        = apperror.Invalid("email", "invalid email address")
	ErrPasswordRequired    = apperror.Invalid("password", "password is required to confirm deletion")
)
