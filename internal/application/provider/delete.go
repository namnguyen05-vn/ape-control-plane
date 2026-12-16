package provider

import (
	"context"

	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
)

// Delete soft-deletes a provider after verifying the actor's password, checking
// Operator Internal protection, and ensuring no active tenants or APs remain linked.
func (s *Service) Delete(ctx context.Context, p identity.Principal, id, password string) error {
	// TODO(member-3):
	// 1. Check p.Require(identity.PermProvidersDelete) and p.CrossTenant.
	// 2. Reject empty password with domainprovider.ErrPasswordRequired, then call s.passwords.VerifyPassword(ctx, p.UserID, password).
	// 3. Load provider via s.providers.GetByID(ctx, id) and call prov.MarkDeleted(p.UserID, now) (blocks Operator Internal).
	// 4. Call s.deps.CheckProviderDependencies(ctx, id); if HasAny() return Conflict error describing linked tenants/APs.
	// 5. Persist via s.providers.SoftDelete(ctx, id, p.UserID, *prov.DeletedAt).
	return apperror.New(apperror.CodeUnavailable, "delete provider is not implemented yet")
}
