// Package user implements the user use cases.
package user

import "ape-control-plane/internal/application/port"

// Service implements the user use cases.
type Service struct {
	users port.UserRepository
}

// NewService builds the user service.
func NewService(users port.UserRepository) *Service {
	return &Service{users: users}
}
