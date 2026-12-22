package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/instance"
)

func decodeBody[T any](t *testing.T, body []byte) T {
	t.Helper()

	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}

	return v
}

func (f *accessFixture) ownerTenant(t *testing.T) *admin.Tenant {
	t.Helper()

	tenant, err := f.store.GetTenant(t.Context(), f.owner.ID.String())
	if err != nil {
		t.Fatal(err)
	}

	return tenant
}

func (f *accessFixture) ownerInstance(t *testing.T) *instance.Instance {
	t.Helper()

	inst, err := f.store.GetByID(t.Context(), f.owner.ID.String(), f.inst.ID)
	if err != nil {
		t.Fatal(err)
	}

	return inst
}

func TestCreateTenantReadsBody(t *testing.T) {
	f := newAccessFixture(t)

	res := f.do(t, "admin", http.MethodPost, "/v1/admin/tenants",
		`{"name":"New Co","plan":"pro","external_id":"org_1","quota":{"max_instances":7},"metadata":{"region":"eu"}}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201: %s", res.Code, res.Body.String())
	}

	got := decodeBody[admin.Tenant](t, res.Body.Bytes())
	if got.Name != "New Co" || got.Plan != "pro" || got.ExternalID != "org_1" || got.Quota.MaxInstances != 7 || got.Metadata["region"] != "eu" {
		t.Fatalf("body was not carried across: %+v", got)
	}

	if res := f.do(t, "admin", http.MethodPost, "/v1/admin/tenants", `{"plan":"pro"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("missing name: got %d, want 400: %s", res.Code, res.Body.String())
	}

	if res := f.do(t, "owner", http.MethodPost, "/v1/admin/tenants", `{"name":"Mine"}`); res.Code != http.StatusForbidden {
		t.Fatalf("member: got %d, want 403: %s", res.Code, res.Body.String())
	}
}

func TestUpdateTenantReadsBody(t *testing.T) {
	for _, tt := range []struct {
		name, caller, body string
		code               int
		wantName, wantPlan string
	}{
		{"admin changes everything", "admin", `{"name":"Renamed","plan":"pro"}`, http.StatusOK, "Renamed", "pro"},
		{"member renames", "owner", `{"name":"Renamed"}`, http.StatusOK, "Renamed", "free"},
		{"member may not change the plan", "owner", `{"name":"Renamed","plan":"pro"}`, http.StatusForbidden, "Owner", "free"},
		{"other tenant", "other", `{"name":"Renamed"}`, http.StatusForbidden, "Owner", "free"},
		{"no tenant", "stray", `{"name":"Renamed"}`, http.StatusForbidden, "Owner", "free"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newAccessFixture(t)

			res := f.do(t, tt.caller, http.MethodPatch, "/v1/admin/tenants/"+f.owner.ID.String(), tt.body)
			if res.Code != tt.code {
				t.Fatalf("got %d, want %d: %s", res.Code, tt.code, res.Body.String())
			}

			if got := f.ownerTenant(t); got.Name != tt.wantName || got.Plan != tt.wantPlan {
				t.Fatalf("stored name %q plan %q, want %q %q", got.Name, got.Plan, tt.wantName, tt.wantPlan)
			}
		})
	}
}

// The tenant is named by the URL. A body that names another one must not
// redirect the update past the access check.
func TestUpdateTenantIgnoresTenantInBody(t *testing.T) {
	f := newAccessFixture(t)
	victim := f.owner.ID.String()

	res := f.do(t, "other", http.MethodPatch, "/v1/admin/tenants/"+f.other.ID.String(),
		`{"name":"Renamed","TenantID":"`+victim+`","tenant_id":"`+victim+`","tenantId":"`+victim+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("got %d, want 200: %s", res.Code, res.Body.String())
	}

	if got := decodeBody[admin.Tenant](t, res.Body.Bytes()); got.ID != f.other.ID || got.Name != "Renamed" {
		t.Fatalf("updated %s %q, want the caller's own tenant renamed", got.ID, got.Name)
	}

	if got := f.ownerTenant(t).Name; got != "Owner" {
		t.Fatalf("the owner's tenant became %q", got)
	}
}

func TestSetQuotaReadsBody(t *testing.T) {
	want := admin.Quota{MaxInstances: 1, MaxCPUMillis: 2, MaxMemoryMB: 3, MaxDiskMB: 4, MaxDomains: 5, MaxSecrets: 6}
	body := `{"max_instances":1,"max_cpu_millis":2,"max_memory_mb":3,"max_disk_mb":4,"max_domains":5,"max_secrets":6}`

	for caller, code := range map[string]int{
		"admin": http.StatusNoContent,
		"owner": http.StatusForbidden,
		"other": http.StatusForbidden,
		"stray": http.StatusForbidden,
	} {
		t.Run(caller, func(t *testing.T) {
			f := newAccessFixture(t)

			res := f.do(t, caller, http.MethodPut, "/v1/admin/tenants/"+f.owner.ID.String()+"/quota", body)
			if res.Code != code {
				t.Fatalf("got %d, want %d: %s", res.Code, code, res.Body.String())
			}

			expect := want
			if code != http.StatusNoContent {
				expect = f.owner.Quota
			}

			if got := f.ownerTenant(t).Quota; got != expect {
				t.Fatalf("stored quota %+v, want %+v", got, expect)
			}
		})
	}
}

func TestQueryAuditLogReadsBody(t *testing.T) {
	f := newAccessFixture(t)
	owner := f.owner.ID.String()

	for _, entry := range []admin.AuditEntry{
		{TenantID: owner, ActorID: "alice", Resource: "secret", Action: "secret.set"},
		{TenantID: owner, ActorID: "bob", Resource: "domain", Action: "domain.add"},
		{TenantID: f.other.ID.String(), ActorID: "mallory", Resource: "secret", Action: "secret.set"},
	} {
		entry.Entity = ctrlplane.NewEntity(id.PrefixAuditEntry)
		if err := f.store.InsertAuditEntry(t.Context(), &entry); err != nil {
			t.Fatal(err)
		}
	}

	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)

	for _, tt := range []struct {
		name, caller, body string
		code, count        int
	}{
		{"no filter", "admin", `{}`, http.StatusOK, 3},
		{"by tenant", "admin", `{"tenant_id":"` + owner + `"}`, http.StatusOK, 2},
		{"by actor", "admin", `{"actor_id":"bob"}`, http.StatusOK, 1},
		{"by action", "admin", `{"action":"secret.set"}`, http.StatusOK, 2},
		{"by resource", "admin", `{"resource":"domain"}`, http.StatusOK, 1},
		{"since", "admin", `{"since":"` + future + `"}`, http.StatusOK, 0},
		{"limit", "admin", `{"limit":1}`, http.StatusOK, 1},
		{"member filters own entries", "owner", `{"action":"secret.set"}`, http.StatusOK, 1},
		{"member names another tenant", "other", `{"tenant_id":"` + owner + `"}`, http.StatusForbidden, 0},
		{"no tenant", "stray", `{"tenant_id":"` + owner + `"}`, http.StatusForbidden, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res := f.do(t, tt.caller, http.MethodPost, "/v1/admin/audit", tt.body)
			if res.Code != tt.code {
				t.Fatalf("got %d, want %d: %s", res.Code, tt.code, res.Body.String())
			}

			if tt.code != http.StatusOK {
				return
			}

			if got := len(decodeBody[admin.AuditResult](t, res.Body.Bytes()).Items); got != tt.count {
				t.Fatalf("got %d entries, want %d: %s", got, tt.count, res.Body.String())
			}
		})
	}
}

func TestCreateInstanceReadsBody(t *testing.T) {
	f := newAccessFixture(t)

	// tenant_id is not part of the request: the instance always lands in the
	// caller's tenant.
	res := f.do(t, "other", http.MethodPost, "/v1/instances",
		`{"name":"api","tenant_id":"`+f.owner.ID.String()+`","labels":{"team":"core"},"services":[{"name":"api","image":"api:1"}]}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("got %d, want 201: %s", res.Code, res.Body.String())
	}

	got := decodeBody[instance.Instance](t, res.Body.Bytes())
	if got.Name != "api" || got.Labels["team"] != "core" || len(got.Services) != 1 || got.Services[0].Image != "api:1" {
		t.Fatalf("body was not carried across: %+v", got)
	}

	if got.TenantID != f.other.ID.String() {
		t.Fatalf("created in tenant %q, want the caller's %q", got.TenantID, f.other.ID)
	}
}

func TestUpdateInstanceReadsBody(t *testing.T) {
	for caller, code := range map[string]int{
		"owner": http.StatusOK,
		"other": http.StatusNotFound,
		"stray": http.StatusForbidden,
	} {
		t.Run(caller, func(t *testing.T) {
			f := newAccessFixture(t)

			res := f.do(t, caller, http.MethodPatch, "/v1/instances/"+f.inst.ID.String(), `{"name":"renamed","labels":{"team":"core"}}`)
			if res.Code != code {
				t.Fatalf("got %d, want %d: %s", res.Code, code, res.Body.String())
			}

			wantName, wantTeam := "web", ""
			if code == http.StatusOK {
				wantName, wantTeam = "renamed", "core"
			}

			if got := f.ownerInstance(t); got.Name != wantName || got.Labels["team"] != wantTeam {
				t.Fatalf("stored name %q labels %v", got.Name, got.Labels)
			}
		})
	}
}

func TestScaleInstanceReadsBody(t *testing.T) {
	for caller, code := range map[string]int{
		"owner": http.StatusNoContent,
		"other": http.StatusNotFound,
		"stray": http.StatusForbidden,
	} {
		t.Run(caller, func(t *testing.T) {
			f := newAccessFixture(t)

			want := f.inst.Services[0].Resources
			if code == http.StatusNoContent {
				want.CPUMillis, want.MemoryMB, want.Replicas = 500, 256, 3
			}

			res := f.do(t, caller, http.MethodPost, "/v1/instances/"+f.inst.ID.String()+"/scale", `{"cpu_millis":500,"memory_mb":256,"replicas":3}`)
			if res.Code != code {
				t.Fatalf("got %d, want %d: %s", res.Code, code, res.Body.String())
			}

			if got := f.ownerInstance(t).Services[0].Resources; got != want {
				t.Fatalf("stored %+v, want %+v", got, want)
			}
		})
	}
}
