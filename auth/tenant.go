package auth

import (
	"context"

	ctrlplane "github.com/xraph/ctrlplane"
)

// RequireTenantScope retrieves Claims that say which tenant's data the caller
// may read. Stores read an empty tenant ID as "every tenant", so only a system
// admin may carry one; anyone else without a tenant gets ErrForbidden.
func RequireTenantScope(ctx context.Context) (*Claims, error) {
	c, err := RequireClaims(ctx)
	if err != nil {
		return nil, err
	}

	if c.TenantID == "" && !c.IsSystemAdmin() {
		return nil, ctrlplane.ErrForbidden
	}

	return c, nil
}

// RequireTenantAccess retrieves Claims allowed to act on the given tenant:
// a member of that tenant, or a system admin. Check it before loading the
// tenant, so a refusal does not reveal whether the ID exists.
func RequireTenantAccess(ctx context.Context, tenantID string) (*Claims, error) {
	c, err := RequireTenantScope(ctx)
	if err != nil {
		return nil, err
	}

	if !c.IsSystemAdmin() && c.TenantID != tenantID {
		return nil, ctrlplane.ErrForbidden
	}

	return c, nil
}
