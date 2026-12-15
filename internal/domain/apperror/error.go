// Package apperror defines the single error model used by every layer.
//
// Domain and application code return *Error values carrying a Code. Delivery
// adapters (HTTP, messaging) translate the Code into a transport status, so no
// layer ever needs to know about another layer's error values.
package apperror

import (
	"errors"
	"fmt"
)

// Code classifies an error independently of the feature that raised it.
type Code string

const (
	CodeInvalidArgument  Code = "INVALID_ARGUMENT"
	CodeNotFound         Code = "NOT_FOUND"
	CodeConflict         Code = "CONFLICT"
	CodeUnauthenticated  Code = "UNAUTHENTICATED"
	CodePermissionDenied Code = "PERMISSION_DENIED"
	CodeUnavailable      Code = "UNAVAILABLE"
	CodeInternal         Code = "INTERNAL"
)

// Error is a classified error. Message is safe to show to API clients;
// the optional cause is for logs only.
type Error struct {
	Code    Code
	Message string
	Field   string
	cause   error
}

// New creates a classified error. Declare package-level sentinels with it.
func New(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Invalid creates an INVALID_ARGUMENT error bound to a request field.
func Invalid(field, message string) *Error {
	return &Error{Code: CodeInvalidArgument, Message: message, Field: field}
}

// Wrap returns a copy of sentinel that carries an internal cause.
// errors.Is(result, sentinel) stays true.
func Wrap(sentinel *Error, cause error) *Error {
	e := *sentinel
	e.cause = cause
	return &e
}

// Error includes the cause, for logging.
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.cause)
	}
	return e.Message
}

// Unwrap exposes the internal cause.
func (e *Error) Unwrap() error { return e.cause }

// Is matches errors with the same code, message and field, so wrapped copies
// of a sentinel still match the sentinel.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code && t.Message == e.Message && t.Field == e.Field
}

// As returns the first classified error in err's chain.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// CodeOf returns the code of err, or CodeInternal for unclassified errors.
func CodeOf(err error) Code {
	if e, ok := As(err); ok {
		return e.Code
	}
	return CodeInternal
}
