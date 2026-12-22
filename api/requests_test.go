package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/instance"
	"github.com/xraph/ctrlplane/network"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/vars"
)

// jsonFields returns the json tag names on t, skipping fields bound
// from the path and fields explicitly suppressed with "-".
func jsonFields(t *testing.T, typ reflect.Type) map[string]struct{} {
	t.Helper()

	out := make(map[string]struct{}, typ.NumField())

	for f := range typ.Fields() {
		tag, ok := f.Tag.Lookup("json")
		if !ok || tag == "-" {
			continue
		}

		out[strings.Split(tag, ",")[0]] = struct{}{}
	}

	return out
}

// TestAPIRequests_MirrorServiceRequests pins the API DTOs to their service
// counterparts.
//
// The DTOs replicate the body fields by hand, because Forge does not bind a
// body into an embedded struct and network's requests claim a json tag that
// collides with the path parameter. So nothing makes them drift-proof: a
// field added to network.AddRouteRequest just
// stays unreachable over HTTP until someone copies it across. That is
// how service_name and hostname went missing. This test fails the moment
// the two sides disagree.
func TestAPIRequests_MirrorServiceRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		service reflect.Type
		api     reflect.Type
		// ignore lists json names carried by the path instead of the body.
		ignore []string
	}{
		{
			name:    "AddRoute",
			service: reflect.TypeFor[network.AddRouteRequest](),
			api:     reflect.TypeFor[AddRouteAPIRequest](),
			ignore:  []string{"instance_id"},
		},
		{
			name:    "UpdateRoute",
			service: reflect.TypeFor[network.UpdateRouteRequest](),
			api:     reflect.TypeFor[UpdateRouteAPIRequest](),
		},
		{
			name:    "CreateInstance",
			service: reflect.TypeFor[instance.CreateRequest](),
			api:     reflect.TypeFor[CreateInstanceRequest](),
		},
		{
			name:    "UpdateInstance",
			service: reflect.TypeFor[instance.UpdateRequest](),
			api:     reflect.TypeFor[UpdateInstanceRequest](),
		},
		{
			name:    "ScaleInstance",
			service: reflect.TypeFor[instance.ScaleRequest](),
			api:     reflect.TypeFor[ScaleInstanceRequest](),
		},
		{
			name:    "UpdateTenant",
			service: reflect.TypeFor[admin.UpdateTenantRequest](),
			api:     reflect.TypeFor[UpdateTenantAPIRequest](),
		},
		{
			name:    "SetQuota",
			service: reflect.TypeFor[admin.Quota](),
			api:     reflect.TypeFor[SetQuotaAPIRequest](),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			want := jsonFields(t, tt.service)
			for _, name := range tt.ignore {
				delete(want, name)
			}

			got := jsonFields(t, tt.api)

			for name := range want {
				if _, ok := got[name]; !ok {
					t.Errorf("%s is missing %q, which %s accepts", tt.api, name, tt.service)
				}
			}

			for name := range got {
				if _, ok := want[name]; !ok {
					t.Errorf("%s exposes %q, which %s does not accept", tt.api, name, tt.service)
				}
			}
		})
	}
}

// Forge reads a body only when the request struct itself has a json tag, so a
// request that embeds its body fields is served with every one of them empty.
func TestRequestsDoNotEmbedStructs(t *testing.T) {
	t.Parallel()

	file, err := parser.ParseFile(token.NewFileSet(), "requests.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.TypeSpec)
		if !ok {
			return true
		}

		if st, ok := spec.Type.(*ast.StructType); ok {
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					t.Errorf("%s embeds a struct; its body fields would never be read", spec.Name.Name)
				}
			}
		}

		return true
	})
}

// TestToServiceRequests_CarryEveryField fails when a field exists on both the
// DTO and the service request but the mapper drops it.
func TestToServiceRequests_CarryEveryField(t *testing.T) {
	t.Parallel()

	services := []provider.ServiceSpec{{Name: "web"}}
	labels := map[string]string{"team": "core"}

	assertNoZeroFields(t, toCreateInstanceRequest(&CreateInstanceRequest{
		Name:           "web",
		DatacenterID:   id.New(id.PrefixDatacenter),
		ProviderName:   "docker",
		Region:         "eu",
		Kind:           provider.KindDeployment,
		Services:       services,
		Labels:         labels,
		Source:         &provider.DeploymentSource{Type: provider.SourceServices},
		Variables:      []vars.Definition{{}},
		VariableValues: map[string]any{"a": 1},
	}))
	assertNoZeroFields(t, toUpdateInstanceRequest(&UpdateInstanceRequest{Name: new("web"), Services: services, Labels: labels}))
	assertNoZeroFields(t, toScaleRequest(&ScaleInstanceRequest{CPUMillis: new(1), MemoryMB: new(1), Replicas: new(1)}))
	assertNoZeroFields(t, toUpdateTenantRequest(&UpdateTenantAPIRequest{Name: new("acme"), Plan: new("pro"), Metadata: labels}))
	assertNoZeroFields(t, toQuota(&SetQuotaAPIRequest{MaxInstances: 1, MaxCPUMillis: 1, MaxMemoryMB: 1, MaxDiskMB: 1, MaxDomains: 1, MaxSecrets: 1}))
}
