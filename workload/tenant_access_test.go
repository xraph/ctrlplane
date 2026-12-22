package workload_test

import (
	"context"
	"errors"
	"testing"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/event"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/store/memory"
	"github.com/xraph/ctrlplane/workload"
)

// The stores read an empty tenant ID as "every tenant". That view is for
// system admins, so a caller whose claims merely lack a tenant is refused.
func TestReadsNeedTenantOrSystemAdmin(t *testing.T) {
	store := memory.New()
	svc := workload.NewService(store, nil, nil, nil, nil, nil, nil, event.NewInMemoryBus(), &auth.NoopProvider{})

	w := &workload.Workload{Entity: ctrlplane.NewEntity(id.PrefixWorkload), TenantID: "owner", Slug: "web"}
	if err := store.InsertWorkload(t.Context(), w); err != nil {
		t.Fatal(err)
	}

	reads := map[string]func(context.Context) (bool, error){
		"get": func(ctx context.Context) (bool, error) {
			got, err := svc.Get(ctx, w.ID)

			return got != nil, err
		},
		"get by slug": func(ctx context.Context) (bool, error) {
			got, err := svc.GetBySlug(ctx, "web")

			return got != nil, err
		},
		"list": func(ctx context.Context) (bool, error) {
			got, err := svc.List(ctx, workload.ListOptions{})

			return got != nil && len(got.Items) > 0, err
		},
	}

	for _, tc := range []struct {
		name   string
		claims *auth.Claims
		want   error
		sees   bool
	}{
		{"no tenant", &auth.Claims{SubjectID: "drifter"}, ctrlplane.ErrForbidden, false},
		{"owner", &auth.Claims{SubjectID: "alice", TenantID: "owner"}, nil, true},
		{"system admin", &auth.Claims{SubjectID: "root", Roles: []string{"system:admin"}}, nil, true},
	} {
		for kind, read := range reads {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				saw, err := read(auth.WithClaims(t.Context(), tc.claims))
				if !errors.Is(err, tc.want) {
					t.Fatalf("got error %v, want %v", err, tc.want)
				}

				if saw != tc.sees {
					t.Fatalf("saw the workload: %v, want %v", saw, tc.sees)
				}
			})
		}
	}
}
