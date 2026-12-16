package tenant

import (
	"context"

	"ape-control-plane/internal/domain/apperror"
	"ape-control-plane/internal/domain/identity"
)

// Delete soft-deletes a tenant after verifying the actor's password and ensuring
// no active sites or APs remain linked.
func (s *Service) Delete(ctx context.Context, p identity.Principal, providerID, tenantID, password string) error {
	// TODO(member-3):
	// 1. Check p.Require(identity.PermTenantsDelete) and p.RequireProvider(providerID).
	// 2. Reject empty password with domaintenant.ErrPasswordRequired, then call s.passwords.VerifyPassword(ctx, p.UserID, password).
	// 3. Load tenant via s.tenants.GetByID(ctx, providerID, tenantID) and call ten.MarkDeleted(p.UserID, now).
	// 4. Call s.deps.CheckTenantDependencies(ctx, providerID, tenantID); if HasAny() return Conflict error describing linked sites/APs.
	// 5. Persist via s.tenants.SoftDelete(ctx, providerID, tenantID, p.UserID, *ten.DeletedAt).
	return apperror.New(apperror.CodeUnavailable, "delete tenant is not implemented yet")
}
