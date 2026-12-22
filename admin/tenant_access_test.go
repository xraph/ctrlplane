package admin_test

import (
	"context"
	"errors"
	"testing"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/event"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/store/memory"
)

// tenantAccessFixture holds two tenants and a service over them. Every
// test reads or writes the target tenant as a different kind of caller.
type tenantAccessFixture struct {
	svc    admin.Service
	store  *memory.Store
	target *admin.Tenant
	other  *admin.Tenant
}

func newTenantAccessFixture(t *testing.T) *tenantAccessFixture {
	t.Helper()

	s := memory.New()
	f := &tenantAccessFixture{
		svc:    admin.NewService(s, s, s, s, provider.NewRegistry(), event.NewInMemoryBus(), &auth.NoopProvider{}),
		store:  s,
		target: &admin.Tenant{Entity: ctrlplane.NewEntity(id.PrefixTenant), Name: "Target", Slug: "target", ExternalID: "org-target", Plan: "free"},
		other:  &admin.Tenant{Entity: ctrlplane.NewEntity(id.PrefixTenant), Name: "Other", Slug: "other", ExternalID: "org-other", Plan: "free"},
	}

	for _, tenant := range []*admin.Tenant{f.target, f.other} {
		if err := s.InsertTenant(t.Context(), tenant); err != nil {
			t.Fatalf("seed tenant: %v", err)
		}

		entry := &admin.AuditEntry{Entity: ctrlplane.NewEntity(id.PrefixAuditEntry), TenantID: tenant.ID.String(), Action: "created"}
		if err := s.InsertAuditEntry(t.Context(), entry); err != nil {
			t.Fatalf("seed audit entry: %v", err)
		}
	}

	return f
}

func (f *tenantAccessFixture) targetID() string { return f.target.ID.String() }

// tenantCaller is one kind of caller and whether it may touch the target
// tenant's record.
type tenantCaller struct {
	name   string
	claims *auth.Claims
	want   error
}

func (f *tenantAccessFixture) callers() []tenantCaller {
	return []tenantCaller{
		{"another tenant", &auth.Claims{SubjectID: "mallory", TenantID: f.other.ID.String()}, ctrlplane.ErrForbidden},
		{"no tenant", &auth.Claims{SubjectID: "drifter"}, ctrlplane.ErrForbidden},
		{"unauthenticated", nil, auth.ErrUnauthorized},
		{"own tenant", &auth.Claims{SubjectID: "alice", TenantID: f.targetID()}, nil},
		{"system admin", adminClaims(), nil},
	}
}

func claimsContext(t *testing.T, claims *auth.Claims) context.Context {
	t.Helper()

	return auth.WithClaims(t.Context(), claims)
}

func TestGetTenantAccess(t *testing.T) {
	f := newTenantAccessFixture(t)

	for _, tc := range f.callers() {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.svc.GetTenant(claimsContext(t, tc.claims), f.targetID())
			if !errors.Is(err, tc.want) {
				t.Fatalf("GetTenant: got error %v, want %v", err, tc.want)
			}

			if tc.want != nil && got != nil {
				t.Fatalf("GetTenant returned a refused record: %+v", got)
			}

			if tc.want == nil && got.ID != f.target.ID {
				t.Fatalf("GetTenant returned %s, want %s", got.ID, f.target.ID)
			}
		})
	}
}

// A refused caller learns nothing about which tenant IDs exist.
func TestGetTenantRefusalDoesNotRevealExistence(t *testing.T) {
	f := newTenantAccessFixture(t)
	ctx := claimsContext(t, &auth.Claims{SubjectID: "mallory", TenantID: f.other.ID.String()})

	_, err := f.svc.GetTenant(ctx, id.New(id.PrefixTenant).String())
	if !errors.Is(err, ctrlplane.ErrForbidden) {
		t.Fatalf("missing tenant: got %v, want ErrForbidden", err)
	}
}

func TestGetTenantByExternalIDAccess(t *testing.T) {
	f := newTenantAccessFixture(t)

	callers := append(f.callers(),
		// Some auth providers put the external organization ID in the claims.
		// Those members still resolve their own tenant, and only their own.
		tenantCaller{"own organization", &auth.Claims{SubjectID: "alice", TenantID: "org-target"}, nil},
		tenantCaller{"another organization", &auth.Claims{SubjectID: "mallory", TenantID: "org-other"}, ctrlplane.ErrForbidden},
	)

	for _, tc := range callers {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.svc.GetTenantByExternalID(claimsContext(t, tc.claims), "org-target")
			if !errors.Is(err, tc.want) {
				t.Fatalf("GetTenantByExternalID: got error %v, want %v", err, tc.want)
			}

			if tc.want != nil && got != nil {
				t.Fatalf("GetTenantByExternalID returned a refused record: %+v", got)
			}

			if tc.want == nil && got.ID != f.target.ID {
				t.Fatalf("GetTenantByExternalID returned %s, want %s", got.ID, f.target.ID)
			}
		})
	}
}

// Only callers who may see the tenant learn that an external ID is unused.
func TestGetTenantByExternalIDMissing(t *testing.T) {
	f := newTenantAccessFixture(t)

	for _, tc := range []tenantCaller{
		{"system admin", adminClaims(), ctrlplane.ErrNotFound},
		{"organization without a tenant yet", &auth.Claims{SubjectID: "new", TenantID: "org-missing"}, ctrlplane.ErrNotFound},
		{"another tenant", &auth.Claims{SubjectID: "mallory", TenantID: f.other.ID.String()}, ctrlplane.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.svc.GetTenantByExternalID(claimsContext(t, tc.claims), "org-missing"); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestGetQuotaAccess(t *testing.T) {
	f := newTenantAccessFixture(t)

	for _, tc := range f.callers() {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.svc.GetQuota(claimsContext(t, tc.claims), f.targetID())
			if !errors.Is(err, tc.want) {
				t.Fatalf("GetQuota: got error %v, want %v", err, tc.want)
			}

			if tc.want != nil && got != nil {
				t.Fatalf("GetQuota returned refused usage: %+v", got)
			}
		})
	}
}

func TestUpdateTenantAccess(t *testing.T) {
	for _, tc := range newTenantAccessFixture(t).callers() {
		t.Run(tc.name, func(t *testing.T) {
			f := newTenantAccessFixture(t)

			// callers() is rebuilt so its tenant IDs match this fixture.
			var claims *auth.Claims

			for _, c := range f.callers() {
				if c.name == tc.name {
					claims = c.claims
				}
			}

			name := "Renamed"

			_, err := f.svc.UpdateTenant(claimsContext(t, claims), f.targetID(), admin.UpdateTenantRequest{
				Name:     &name,
				Metadata: map[string]string{"changed": "yes"},
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("UpdateTenant: got error %v, want %v", err, tc.want)
			}

			stored, err := f.store.GetTenant(t.Context(), f.targetID())
			if err != nil {
				t.Fatal(err)
			}

			changed := stored.Name == name && stored.Metadata["changed"] == "yes"
			if changed != (tc.want == nil) {
				t.Fatalf("stored name %q, metadata %v after error %v", stored.Name, stored.Metadata, tc.want)
			}
		})
	}
}

// A tenant may rename itself but never pick its own plan. The refusal
// covers the whole request, so no other field in it is saved either.
func TestUpdateTenantPlanNeedsSystemAdmin(t *testing.T) {
	plan, name := "enterprise", "Renamed"

	t.Run("own tenant refused", func(t *testing.T) {
		f := newTenantAccessFixture(t)
		ctx := claimsContext(t, &auth.Claims{SubjectID: "alice", TenantID: f.targetID()})

		_, err := f.svc.UpdateTenant(ctx, f.targetID(), admin.UpdateTenantRequest{Name: &name, Plan: &plan})
		if !errors.Is(err, ctrlplane.ErrForbidden) {
			t.Fatalf("got %v, want ErrForbidden", err)
		}

		stored, err := f.store.GetTenant(t.Context(), f.targetID())
		if err != nil {
			t.Fatal(err)
		}

		if stored.Plan != "free" || stored.Name != "Target" {
			t.Fatalf("refused update was saved: plan %q, name %q", stored.Plan, stored.Name)
		}
	})

	t.Run("system admin allowed", func(t *testing.T) {
		f := newTenantAccessFixture(t)

		got, err := f.svc.UpdateTenant(claimsContext(t, adminClaims()), f.targetID(), admin.UpdateTenantRequest{Plan: &plan})
		if err != nil {
			t.Fatal(err)
		}

		if got.Plan != plan {
			t.Fatalf("plan: got %q, want %q", got.Plan, plan)
		}
	})
}

func TestQueryAuditLogAccess(t *testing.T) {
	f := newTenantAccessFixture(t)
	target, other := f.targetID(), f.other.ID.String()

	for _, tc := range []struct {
		name   string
		claims *auth.Claims
		filter string
		want   error
		sees   []string
	}{
		{"another tenant's log", &auth.Claims{SubjectID: "mallory", TenantID: other}, target, ctrlplane.ErrForbidden, nil},
		{"no filter stays in own tenant", &auth.Claims{SubjectID: "mallory", TenantID: other}, "", nil, []string{other}},
		{"own tenant's log", &auth.Claims{SubjectID: "alice", TenantID: target}, target, nil, []string{target}},
		{"no tenant", &auth.Claims{SubjectID: "drifter"}, "", ctrlplane.ErrForbidden, nil},
		{"unauthenticated", nil, target, auth.ErrUnauthorized, nil},
		{"system admin sees one tenant", adminClaims(), target, nil, []string{target}},
		{"system admin sees every tenant", adminClaims(), "", nil, []string{target, other}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.svc.QueryAuditLog(claimsContext(t, tc.claims), admin.AuditQuery{TenantID: tc.filter, Limit: 10})
			if !errors.Is(err, tc.want) {
				t.Fatalf("QueryAuditLog: got error %v, want %v", err, tc.want)
			}

			seen := map[string]bool{}

			if got != nil {
				for _, entry := range got.Items {
					seen[entry.TenantID] = true
				}
			}

			if len(seen) != len(tc.sees) {
				t.Fatalf("saw tenants %v, want %v", seen, tc.sees)
			}

			for _, tenant := range tc.sees {
				if !seen[tenant] {
					t.Fatalf("saw tenants %v, want %v", seen, tc.sees)
				}
			}
		})
	}
}
