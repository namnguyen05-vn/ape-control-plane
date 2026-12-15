// Package user exposes the user HTTP endpoints.
package user

// UseCases is the part of application/user this handler needs.
type UseCases interface{}

// Handler serves the user endpoints.
type Handler struct{ uc UseCases }

// New creates the handler.
func New(uc UseCases) *Handler { return &Handler{uc: uc} }
