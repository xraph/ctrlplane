package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/xraph/ctrlplane/telemetry"
)

// instanceLists are the routes that return a plain JSON array for one
// instance.
var instanceLists = []string{"/health/checks", "/domains", "/routes", "/secrets", "/metrics", "/logs", "/traces"}

// seedInstanceLists gives the owner's instance one row, marked "row4242", for
// every list route.
func seedInstanceLists(t *testing.T, f *accessFixture) {
	t.Helper()

	for path, body := range map[string]string{
		"/domains":       `{"hostname":"row4242.example.com"}`,
		"/routes":        `{"path":"/row4242","port":80,"service_name":"web","hostname":"acme.example.com","protocol":"http","upstream_origin":"http://web:80"}`,
		"/health/checks": `{"name":"row4242","type":"http","target":"http://localhost"}`,
		"/secrets":       `{"key":"row4242","value":"hunter2","type":"env"}`,
	} {
		if res := f.do(t, "owner", http.MethodPost, "/v1/instances/"+f.inst.ID.String()+path, body); res.Code != http.StatusCreated {
			t.Fatalf("seed %s: %d %s", path, res.Code, res.Body.String())
		}
	}

	tenant, now := f.owner.ID.String(), time.Now()

	if err := f.store.InsertMetrics(t.Context(), []telemetry.Metric{{InstanceID: f.inst.ID, TenantID: tenant, Name: "row4242", Timestamp: now}}); err != nil {
		t.Fatal(err)
	}

	if err := f.store.InsertLogs(t.Context(), []telemetry.LogEntry{{InstanceID: f.inst.ID, TenantID: tenant, Message: "row4242", Timestamp: now}}); err != nil {
		t.Fatal(err)
	}

	if err := f.store.InsertTraces(t.Context(), []telemetry.Trace{{InstanceID: f.inst.ID, TenantID: tenant, TraceID: "row4242", Timestamp: now}}); err != nil {
		t.Fatal(err)
	}
}

func TestInstanceListRoutes(t *testing.T) {
	f := newAccessFixture(t)
	seedInstanceLists(t, f)

	for _, path := range instanceLists {
		url := "/v1/instances/" + f.inst.ID.String() + path

		t.Run("owner "+path, func(t *testing.T) {
			res := f.do(t, "owner", http.MethodGet, url, "")
			if res.Code != http.StatusOK {
				t.Fatalf("got %d, want 200: %s", res.Code, res.Body.String())
			}

			if rows := decodeBody[[]json.RawMessage](t, res.Body.Bytes()); len(rows) != 1 || !strings.Contains(string(rows[0]), "row4242") {
				t.Fatalf("got %s, want the seeded row", res.Body.String())
			}

			if strings.Contains(res.Body.String(), "hunter2") {
				t.Fatalf("a secret value was returned: %s", res.Body.String())
			}
		})

		for _, caller := range []string{"other", "stray"} {
			t.Run(caller+" "+path, func(t *testing.T) {
				res := f.do(t, caller, http.MethodGet, url, "")

				want := http.StatusNotFound
				if caller == "stray" {
					want = http.StatusForbidden
				}

				if res.Code != want {
					t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
				}

				if strings.Contains(res.Body.String(), "row4242") {
					t.Fatalf("saw the owner's row: %s", res.Body.String())
				}
			})
		}
	}
}

// An empty list is [], never null, so clients can iterate over it.
func TestInstanceListRoutesReturnEmptyArray(t *testing.T) {
	f := newAccessFixture(t)

	for _, path := range instanceLists {
		t.Run(path, func(t *testing.T) {
			res := f.do(t, "owner", http.MethodGet, "/v1/instances/"+f.inst.ID.String()+path, "")
			if got := strings.TrimSpace(res.Body.String()); res.Code != http.StatusOK || got != "[]" {
				t.Fatalf("got %d %s, want 200 []", res.Code, got)
			}
		})
	}
}

// Provider keys can name one tenant's cloud connection, so the list is for
// system admins, like the other deployment-wide admin routes.
func TestListProvidersRoute(t *testing.T) {
	f := newAccessFixture(t)

	for caller, want := range map[string]int{
		"admin": http.StatusOK,
		"owner": http.StatusForbidden,
		"other": http.StatusForbidden,
		"stray": http.StatusForbidden,
	} {
		t.Run(caller, func(t *testing.T) {
			res := f.do(t, caller, http.MethodGet, "/v1/admin/providers", "")
			if res.Code != want {
				t.Fatalf("got %d, want %d: %s", res.Code, want, res.Body.String())
			}

			if strings.Contains(res.Body.String(), `"fake"`) != (want == http.StatusOK) {
				t.Fatalf("unexpected body: %s", res.Body.String())
			}
		})
	}
}
