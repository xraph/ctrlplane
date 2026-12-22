package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/app"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/health"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/instance"
	"github.com/xraph/ctrlplane/metrics"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/store/memory"
)

// tokenAuth maps a bearer token straight to the claims it stands for.
type tokenAuth struct {
	auth.NoopProvider

	claims map[string]*auth.Claims
}

func (a *tokenAuth) Authenticate(_ context.Context, token string) (*auth.Claims, error) {
	if c := a.claims[strings.TrimPrefix(token, "Bearer ")]; c != nil {
		return c, nil
	}

	return nil, auth.ErrUnauthorized
}

// sampledMetrics always has a usage sample, whichever instance is asked for.
type sampledMetrics struct{ metrics.Service }

func (sampledMetrics) Latest(id.ID) (metrics.Sample, bool) {
	return metrics.Sample{MemoryUsedMB: 4242}, true
}

func (sampledMetrics) Range(context.Context, id.ID, metrics.RangeQuery) (metrics.Series, error) {
	return metrics.Series{{MemoryUsedMB: 4242}}, nil
}

func (sampledMetrics) Watch(context.Context, id.ID) (<-chan metrics.Sample, error) {
	ch := make(chan metrics.Sample, 1)
	ch <- metrics.Sample{MemoryUsedMB: 4242}

	close(ch)

	return ch, nil
}

// reportingHealth sends one result to every watcher, whichever instance is
// watched.
type reportingHealth struct{ health.Service }

func (reportingHealth) Watch(_ context.Context, instanceID id.ID) (<-chan *health.HealthResult, error) {
	ch := make(chan *health.HealthResult, 1)
	ch <- &health.HealthResult{InstanceID: instanceID, Message: "result 4242"}

	close(ch)

	return ch, nil
}

// fakeProvider accepts every provision and scale call.
type fakeProvider struct{ provider.Provider }

func (fakeProvider) Info() provider.ProviderInfo { return provider.ProviderInfo{Name: "fake"} }

func (fakeProvider) Capabilities() []provider.Capability { return nil }

func (fakeProvider) Provision(context.Context, provider.ProvisionRequest) (*provider.ProvisionResult, error) {
	return &provider.ProvisionResult{ProviderRef: "fake"}, nil
}

func (fakeProvider) Scale(context.Context, id.ID, provider.ResourceSpec) error { return nil }

type accessFixture struct {
	handler http.Handler
	store   *memory.Store
	owner   *admin.Tenant
	other   *admin.Tenant
	inst    *instance.Instance
}

// newAccessFixture seeds an owner tenant with one instance and signs in
// four callers: "owner", "other" (a different tenant), "stray" (signed in
// but in no tenant) and "admin".
func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()

	s := memory.New()
	owner := &admin.Tenant{Entity: ctrlplane.NewEntity(id.PrefixTenant), Name: "Owner", Slug: "owner", Plan: "free"}
	other := &admin.Tenant{Entity: ctrlplane.NewEntity(id.PrefixTenant), Name: "Other", Slug: "other", Plan: "free"}

	for _, tenant := range []*admin.Tenant{owner, other} {
		if err := s.InsertTenant(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
	}

	inst := &instance.Instance{
		Entity:       ctrlplane.NewEntity(id.PrefixInstance),
		TenantID:     owner.ID.String(),
		Name:         "web",
		Slug:         "web",
		ProviderName: "fake",
		Services:     []provider.ServiceSpec{{Name: "web", Image: "web:1", Resources: provider.ResourceSpec{CPUMillis: 100, MemoryMB: 128, Replicas: 1}}},
	}
	if err := s.Insert(t.Context(), inst); err != nil {
		t.Fatal(err)
	}

	cp, err := app.New(app.WithStore(s), app.WithProvider("fake", fakeProvider{}), app.WithDefaultProvider("fake"), app.WithAuth(&tokenAuth{claims: map[string]*auth.Claims{
		"owner": {SubjectID: "alice", TenantID: owner.ID.String()},
		"other": {SubjectID: "mallory", TenantID: other.ID.String()},
		"stray": {SubjectID: "eve"},
		"admin": {SubjectID: "root", Roles: []string{"system:admin"}},
	}}))
	if err != nil {
		t.Fatal(err)
	}

	cp.Metrics = sampledMetrics{}
	cp.Health = reportingHealth{cp.Health}

	return &accessFixture{handler: New(cp, nil).Handler(), store: s, owner: owner, other: other, inst: inst}
}

func (f *accessFixture) do(t *testing.T, caller, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	// Streams run until the client leaves, so every request gets a deadline.
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	req := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+caller)
	req.Header.Set("Content-Type", "application/json")

	res := httptest.NewRecorder()
	f.handler.ServeHTTP(res, req)

	return res
}

func TestTenantRoutesRefuseOtherTenants(t *testing.T) {
	f := newAccessFixture(t)

	for _, route := range []struct{ name, method, path string }{
		{"read", http.MethodGet, ""},
		{"quota", http.MethodGet, "/quota"},
		{"update", http.MethodPatch, ""},
	} {
		for caller, want := range map[string]int{
			"other": http.StatusForbidden,
			"owner": http.StatusOK,
			"admin": http.StatusOK,
		} {
			t.Run(route.name+" by "+caller, func(t *testing.T) {
				res := f.do(t, caller, route.method, "/v1/admin/tenants/"+f.owner.ID.String()+route.path, `{"name":"Renamed"}`)
				if res.Code != want {
					t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
				}
			})
		}
	}
}

func TestAuditRouteStaysInTenant(t *testing.T) {
	f := newAccessFixture(t)

	entry := &admin.AuditEntry{Entity: ctrlplane.NewEntity(id.PrefixAuditEntry), TenantID: f.owner.ID.String(), Action: "secret.set"}
	if err := f.store.InsertAuditEntry(t.Context(), entry); err != nil {
		t.Fatal(err)
	}

	for caller, sees := range map[string]bool{"other": false, "owner": true, "admin": true} {
		t.Run(caller, func(t *testing.T) {
			res := f.do(t, caller, http.MethodPost, "/v1/admin/audit", `{"since":"2020-01-01T00:00:00Z","until":"2100-01-01T00:00:00Z","limit":10}`)
			if res.Code != http.StatusOK {
				t.Fatalf("got %d, want 200: %s", res.Code, res.Body.String())
			}

			if strings.Contains(res.Body.String(), "secret.set") != sees {
				t.Fatalf("saw the owner's entry: %v, want %v: %s", !sees, sees, res.Body.String())
			}
		})
	}
}

func TestInstanceReadsRefuseOtherTenants(t *testing.T) {
	f := newAccessFixture(t)
	base := "/v1/instances/" + f.inst.ID.String()

	for _, path := range []string{"/usage", "/usage/range", "/usage/stream", "/health/stream"} {
		for caller, sees := range map[string]bool{"other": false, "owner": true, "admin": true} {
			t.Run(caller+" "+path, func(t *testing.T) {
				res := f.do(t, caller, http.MethodGet, base+path, "")
				if strings.Contains(res.Body.String(), "4242") != sees {
					t.Fatalf("saw the sample: %v, want %v: %d %s", !sees, sees, res.Code, res.Body.String())
				}

				// Forge sends a stream's 200 before the handler runs, so a
				// refused stream ends without events instead of with a 404.
				want := http.StatusOK
				if !sees && !strings.HasSuffix(path, "/stream") {
					want = http.StatusNotFound
				}

				if res.Code != want {
					t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
				}
			})
		}
	}
}

// A record created under an instance must belong to the caller's own
// instance, or one tenant could route traffic to another's workload.
func TestInstanceChildrenRefuseOtherTenants(t *testing.T) {
	for path, body := range map[string]string{
		"/domains":       `{"hostname":"acme.example.com"}`,
		"/routes":        `{"path":"/","port":80,"service_name":"web","hostname":"acme.example.com","protocol":"http","upstream_origin":"http://web:80"}`,
		"/health/checks": `{"name":"up","type":"http","target":"http://localhost"}`,
		"/secrets":       `{"key":"TOKEN","value":"x","type":"env"}`,
	} {
		for caller, want := range map[string]int{
			"other": http.StatusNotFound,
			"owner": http.StatusCreated,
			"admin": http.StatusCreated,
		} {
			t.Run(caller+" "+path, func(t *testing.T) {
				f := newAccessFixture(t)

				res := f.do(t, caller, http.MethodPost, "/v1/instances/"+f.inst.ID.String()+path, body)
				if res.Code != want {
					t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
				}
			})
		}
	}
}
