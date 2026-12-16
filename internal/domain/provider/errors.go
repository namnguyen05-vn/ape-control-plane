// Package provider holds the Provider aggregate, invariants, and domain errors.
// It performs no I/O.
package provider

import "ape-control-plane/internal/domain/apperror"

// Sentinel errors returned by provider domain operations and repositories.
var (
	ErrNotFound            = apperror.New(apperror.CodeNotFound, "provider not found")
	ErrCodeAlreadyExists   = apperror.Invalid("code", "provider code already exists")
	ErrInternalProtected   = apperror.New(apperror.CodeConflict, "operator internal provider cannot be locked or deleted")
	ErrAlreadyLocked       = apperror.New(apperror.CodeConflict, "provider is already locked")
	ErrNotLocked           = apperror.New(apperror.CodeConflict, "provider is not locked")
	ErrConfirmNameMismatch = apperror.Invalid("confirmName", "confirmation name does not match provider name")
	ErrHasDependencies     = apperror.New(apperror.CodeConflict, "provider cannot be deleted while it still has linked resources")
	ErrNameRequired        = apperror.Invalid("name", "provider name is required")
	ErrCodeRequired        = apperror.Invalid("code", "provider code is required")
	ErrCodeInvalid         = apperror.Invalid("code", "provider code must contain only uppercase A-Z and 0-9 (max 64 characters)")
	ErrOwnerEmailRequired  = apperror.Invalid("ownerEmail", "owner account email is required")
	ErrEmailInvalid        = apperror.Invalid("email", "invalid email address")
	ErrPasswordRequired    = apperror.Invalid("password", "password is required to confirm deletion")
)
