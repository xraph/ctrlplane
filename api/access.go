package api

import (
	"context"

	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/id"
)

// requireInstanceAccess refuses a caller whose tenant does not own the
// instance. Handlers call it when the service behind them only takes an
// instance ID, or stamps a new record with the caller's tenant without
// checking the instance. System admins may reach any tenant's instance.
func (a *API) requireInstanceAccess(ctx context.Context, instanceID id.ID) error {
	claims, err := auth.RequireTenantScope(ctx)
	if err != nil {
		return mapError(err)
	}

	if claims.IsSystemAdmin() {
		return nil
	}

	if _, err := a.cp.Instances.Get(ctx, instanceID); err != nil {
		return mapError(err)
	}

	return nil
}
