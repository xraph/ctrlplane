package telemetry_test

import (
	"context"
	"errors"
	"testing"
	"time"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/store/memory"
	"github.com/xraph/ctrlplane/telemetry"
)

// Metrics, logs and traces belong to the tenant stamped on each row, so
// knowing another tenant's instance ID must not be enough to read them.
func TestQueriesStayInTenant(t *testing.T) {
	store := memory.New()
	svc := telemetry.NewService(store, &auth.NoopProvider{})
	inst := id.New(id.PrefixInstance)
	now := time.Now()

	if err := errors.Join(
		svc.PushMetrics(t.Context(), []telemetry.Metric{{InstanceID: inst, TenantID: "owner", Name: "cpu", Timestamp: now}}),
		svc.PushLogs(t.Context(), []telemetry.LogEntry{{InstanceID: inst, TenantID: "owner", Message: "secret", Timestamp: now}}),
		svc.PushTraces(t.Context(), []telemetry.Trace{{InstanceID: inst, TenantID: "owner", TraceID: "t1", Timestamp: now}}),
	); err != nil {
		t.Fatal(err)
	}

	queries := map[string]func(context.Context) (int, error){
		"metrics": func(ctx context.Context) (int, error) {
			rows, err := svc.QueryMetrics(ctx, telemetry.MetricQuery{InstanceID: inst})

			return len(rows), err
		},
		"logs": func(ctx context.Context) (int, error) {
			rows, err := svc.QueryLogs(ctx, telemetry.LogQuery{InstanceID: inst})

			return len(rows), err
		},
		"traces": func(ctx context.Context) (int, error) {
			rows, err := svc.QueryTraces(ctx, telemetry.TraceQuery{InstanceID: inst})

			return len(rows), err
		},
	}

	for _, tc := range []struct {
		name   string
		claims *auth.Claims
		want   error
		rows   int
	}{
		{"another tenant", &auth.Claims{SubjectID: "mallory", TenantID: "other"}, nil, 0},
		{"no tenant", &auth.Claims{SubjectID: "drifter"}, ctrlplane.ErrForbidden, 0},
		{"unauthenticated", nil, auth.ErrUnauthorized, 0},
		{"owner", &auth.Claims{SubjectID: "alice", TenantID: "owner"}, nil, 1},
		{"system admin", &auth.Claims{SubjectID: "root", Roles: []string{"system:admin"}}, nil, 1},
	} {
		for kind, query := range queries {
			t.Run(tc.name+"/"+kind, func(t *testing.T) {
				rows, err := query(auth.WithClaims(t.Context(), tc.claims))
				if !errors.Is(err, tc.want) {
					t.Fatalf("got error %v, want %v", err, tc.want)
				}

				if rows != tc.rows {
					t.Fatalf("got %d rows, want %d", rows, tc.rows)
				}
			})
		}
	}
}
