package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/store/memory"
)

// adminClaims returns a system-admin Claims set for tests that need
// to call admin-gated methods (CreateTenant/SetQuota/etc.).
func adminClaims() *auth.Claims {
	return &auth.Claims{
		SubjectID: "system",
		Roles:     []string{"system:admin"},
	}
}

// newServiceForGetByExternalID builds the minimum admin.Service needed
// for the new lookup. The other dependencies are nil because the
// targeted method only touches `store` + the auth-from-context check.
func newServiceForGetByExternalID(t *testing.T) (admin.Service, *memory.Store) {
	t.Helper()

	store := memory.New()
	svc := admin.NewService(store, nil, nil, nil, nil, nil, nil)

	return svc, store
}

func TestService_GetTenantByExternalID_unauthenticated_rejected(t *testing.T) {
	svc, _ := newServiceForGetByExternalID(t)

	// auth.RequireClaims returns auth.ErrUnauthorized (sibling sentinel
	// to ctrlplane.ErrUnauthorized — same message, different value).
	_, err := svc.GetTenantByExternalID(context.Background(), "anything")
	if !errors.Is(err, auth.ErrUnauthorized) {
		t.Fatalf("want auth.ErrUnauthorized, got %v", err)
	}
}
