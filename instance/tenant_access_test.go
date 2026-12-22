package instance_test

import (
	"context"
	"errors"
	"testing"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/event"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/instance"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/store/memory"
)

// crossTenantStore mirrors the Mongo store, whose GetByID reads an empty
// tenant ID as "whichever tenant owns it" and leaves the gate to the
// service.
type crossTenantStore struct {
	*memory.Store

	inst *instance.Instance
}

func (s *crossTenantStore) GetByID(ctx context.Context, tenantID string, instanceID id.ID) (*instance.Instance, error) {
	if tenantID == "" && instanceID == s.inst.ID {
		return s.inst, nil
	}

	return s.Store.GetByID(ctx, tenantID, instanceID)
}

func TestReadsNeedTenantOrSystemAdmin(t *testing.T) {
	inst := &instance.Instance{Entity: ctrlplane.NewEntity(id.PrefixInstance), TenantID: "owner", ProviderName: "missing"}

	store := &crossTenantStore{Store: memory.New(), inst: inst}
	if err := store.Insert(t.Context(), inst); err != nil {
		t.Fatal(err)
	}

	svc := instance.NewService(store, provider.NewRegistry(), event.NewInMemoryBus(), &auth.NoopProvider{}, nil)

	reads := map[string]func(context.Context) error{
		"get": func(ctx context.Context) error {
			_, err := svc.Get(ctx, inst.ID)

			return err
		},
		"logs": func(ctx context.Context) error {
			_, err := svc.Logs(ctx, inst.ID, instance.LogsOptions{})

			return err
		},
		"resources": func(ctx context.Context) error {
			_, err := svc.Resources(ctx, inst.ID)

			return err
		},
	}

	for _, tc := range []struct {
		name    string
		claims  *auth.Claims
		refused bool
	}{
		{"no tenant", &auth.Claims{SubjectID: "drifter"}, true},
		{"owner", &auth.Claims{SubjectID: "alice", TenantID: "owner"}, false},
		{"system admin", &auth.Claims{SubjectID: "root", Roles: []string{"system:admin"}}, false},
	} {
		for kind, read := range reads {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				err := read(auth.WithClaims(t.Context(), tc.claims))
				if errors.Is(err, ctrlplane.ErrForbidden) != tc.refused {
					t.Fatalf("got %v, want refused: %v", err, tc.refused)
				}

				// No provider is registered, so an allowed logs or resources
				// call gets past the tenant gate and stops there.
				if !tc.refused && kind != "get" && !errors.Is(err, provider.ErrProviderNotFound) {
					t.Fatalf("got %v, want provider.ErrProviderNotFound", err)
				}
			})
		}
	}
}
