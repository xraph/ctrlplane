package auth

import (
	"errors"
	"testing"

	ctrlplane "github.com/xraph/ctrlplane"
)

func TestRequireTenantScopeAndAccess(t *testing.T) {
	admin := []string{"system:admin"}

	for _, tc := range []struct {
		name          string
		claims        *Claims
		scope, access error
	}{
		{"absent", nil, ErrUnauthorized, ErrUnauthorized},
		{"no tenant", &Claims{SubjectID: "user"}, ctrlplane.ErrForbidden, ctrlplane.ErrForbidden},
		{"another tenant", &Claims{SubjectID: "user", TenantID: "other"}, nil, ctrlplane.ErrForbidden},
		{"own tenant", &Claims{SubjectID: "user", TenantID: "tenant"}, nil, nil},
		{"admin without a tenant", &Claims{SubjectID: "root", Roles: admin}, nil, nil},
		{"admin in another tenant", &Claims{SubjectID: "root", TenantID: "other", Roles: admin}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := WithClaims(t.Context(), tc.claims)

			if _, err := RequireTenantScope(ctx); !errors.Is(err, tc.scope) {
				t.Errorf("RequireTenantScope: got %v, want %v", err, tc.scope)
			}

			if _, err := RequireTenantAccess(ctx, "tenant"); !errors.Is(err, tc.access) {
				t.Errorf("RequireTenantAccess: got %v, want %v", err, tc.access)
			}
		})
	}
}
