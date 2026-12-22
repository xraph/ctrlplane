package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/xraph/forge"

	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/app"
	"github.com/xraph/ctrlplane/deploy"
	"github.com/xraph/ctrlplane/health"
	"github.com/xraph/ctrlplane/instance"
	"github.com/xraph/ctrlplane/network"
	"github.com/xraph/ctrlplane/secrets"
	"github.com/xraph/ctrlplane/telemetry"
)

// API wires all Forge-style HTTP handlers together.
type API struct {
	cp     *app.CtrlPlane
	router forge.Router

	// registered is set once the routes are on router, so that Handler can
	// be called again without registering them twice.
	registered bool
}

// New creates an API from a CtrlPlane instance.
func New(cp *app.CtrlPlane, router forge.Router) *API {
	return &API{cp: cp, router: router}
}

// Handler returns the fully assembled http.Handler with all routes.
// It creates an internal Forge router, registers all routes with OpenAPI
// metadata, wraps with auth middleware, and returns the result.
//
// It panics when a route cannot be registered, since the API would otherwise
// be served with routes missing.
func (a *API) Handler() http.Handler {
	if a.router == nil {
		a.router = forge.NewRouter()
	}

	if !a.registered {
		if err := a.RegisterRoutes(a.router); err != nil {
			panic(fmt.Sprintf("ctrlplane: %v", err))
		}
	}

	return a.authMiddleware(a.router.Handler())
}

// RegisterRoutes registers all API routes into the given Forge router
// with full OpenAPI metadata. Use this for Forge extension integration.
// The error names every route that could not be registered.
func (a *API) RegisterRoutes(router forge.Router) error {
	protectRoutes := router.Group("")
	protectRoutes.Use(a.AuthForgeMiddleware())

	err := errors.Join(
		a.registerInstanceRoutes(protectRoutes),
		a.registerDeployRoutes(protectRoutes),
		a.registerHealthRoutes(protectRoutes),
		a.registerTelemetryRoutes(protectRoutes),
		a.registerNetworkRoutes(protectRoutes),
		a.registerSecretsRoutes(protectRoutes),
		a.registerAdminRoutes(protectRoutes),
		a.registerStreamRoutes(protectRoutes),
		a.registerUsageRoutes(protectRoutes),
	)
	if err != nil {
		return err
	}

	if router == a.router {
		a.registered = true
	}

	return nil
}

// registerUsageRoutes wires the live resource-usage endpoints. The
// /usage path namespace is intentionally distinct from the existing
// telemetry /metrics routes — they're a separate concept (the
// in-memory ring buffer fed by docker stats every 10s) used by the
// workspace dashboard cards.
func (a *API) registerUsageRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "usage")

	g.GET("/instances/:instanceId/usage", a.getInstanceUsage,
		forge.WithSummary("Get latest instance usage"),
		forge.WithDescription("Returns the most recent usage sample stored for the instance."),
		forge.WithOperationID("getInstanceUsage"),
	)
	g.GET("/instances/:instanceId/usage/range", a.getInstanceUsageRange,
		forge.WithSummary("Range-query instance usage"),
		forge.WithDescription("Returns a downsampled time-series of usage samples (?range=1h&resolution=auto)."),
		forge.WithOperationID("getInstanceUsageRange"),
	)
	g.EventStream("/instances/:instanceId/usage/stream", a.streamInstanceUsage,
		forge.WithSummary("Stream instance usage"),
		forge.WithDescription("SSE stream of usage samples as the poller produces them."),
		forge.WithOperationID("streamInstanceUsage"),
	)

	g.GET("/workloads/:workloadId/usage/range", a.getWorkloadUsageRange,
		forge.WithSummary("Range-query workload usage"),
		forge.WithDescription("Returns the workload-aggregated time-series summed across replicas."),
		forge.WithOperationID("getWorkloadUsageRange"),
	)
	g.EventStream("/workloads/:workloadId/usage/stream", a.streamWorkloadUsage,
		forge.WithSummary("Stream workload usage"),
		forge.WithDescription("SSE stream of per-replica usage samples tagged with replica metadata."),
		forge.WithOperationID("streamWorkloadUsage"),
	)

	return g.err()
}

// registerStreamRoutes wires the Server-Sent Events endpoints for
// per-instance and per-workload health + logs streaming. Mounted on
// the same auth-protected group as the rest of the API; SSE auth
// supports both the existing Authorization header AND a ?token=
// query param promotion (see auth/sse_middleware.go) so browser
// EventSource clients work without custom headers.
func (a *API) registerStreamRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "streaming")

	g.EventStream("/instances/:instanceId/health/stream", a.streamInstanceHealth,
		forge.WithSummary("Stream instance health"),
		forge.WithDescription("Server-Sent Events stream of HealthResults for the instance."),
		forge.WithOperationID("streamInstanceHealth"),
	)
	g.EventStream("/instances/:instanceId/logs/stream", a.streamInstanceLogs,
		forge.WithSummary("Stream instance logs"),
		forge.WithDescription("Server-Sent Events stream of structured stdout/stderr log lines."),
		forge.WithOperationID("streamInstanceLogs"),
	)
	g.EventStream("/workloads/:workloadId/health/stream", a.streamWorkloadHealth,
		forge.WithSummary("Stream workload health"),
		forge.WithDescription("Fans in HealthResults from every replica."),
		forge.WithOperationID("streamWorkloadHealth"),
	)
	g.EventStream("/workloads/:workloadId/logs/stream", a.streamWorkloadLogs,
		forge.WithSummary("Stream workload logs"),
		forge.WithDescription("Fans in stdout/stderr from every replica, tagged with replica metadata."),
		forge.WithOperationID("streamWorkloadLogs"),
	)

	return g.err()
}

// registerInstanceRoutes registers all instance management routes.
func (a *API) registerInstanceRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "instances")

	g.POST("/instances", a.createInstance,
		forge.WithSummary("Create instance"),
		forge.WithDescription("Provisions a new application instance."),
		forge.WithOperationID("createInstance"),
		forge.WithRequestSchema(CreateInstanceRequest{}),
		forge.WithCreatedResponse(instance.Instance{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances", a.listInstances,
		forge.WithSummary("List instances"),
		forge.WithDescription("Returns a paginated list of instances."),
		forge.WithOperationID("listInstances"),
		forge.WithRequestSchema(ListInstancesRequest{}),
		forge.WithPaginatedResponse(instance.Instance{}, http.StatusOK),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId", a.getInstance,
		forge.WithSummary("Get instance"),
		forge.WithDescription("Returns details of a specific instance."),
		forge.WithOperationID("getInstance"),
		forge.WithResponseSchema(http.StatusOK, "Instance details", instance.Instance{}),
		forge.WithErrorResponses(),
	)

	g.PATCH("/instances/:instanceId", a.updateInstance,
		forge.WithSummary("Update instance"),
		forge.WithDescription("Updates mutable fields of an instance."),
		forge.WithOperationID("updateInstance"),
		forge.WithRequestSchema(UpdateInstanceRequest{}),
		forge.WithResponseSchema(http.StatusOK, "Updated instance", instance.Instance{}),
		forge.WithErrorResponses(),
	)

	g.DELETE("/instances/:instanceId", a.deleteInstance,
		forge.WithSummary("Delete instance"),
		forge.WithDescription("Destroys an instance and its resources."),
		forge.WithOperationID("deleteInstance"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/start", a.startInstance,
		forge.WithSummary("Start instance"),
		forge.WithDescription("Starts a stopped instance."),
		forge.WithOperationID("startInstance"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/stop", a.stopInstance,
		forge.WithSummary("Stop instance"),
		forge.WithDescription("Stops a running instance."),
		forge.WithOperationID("stopInstance"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/restart", a.restartInstance,
		forge.WithSummary("Restart instance"),
		forge.WithDescription("Restarts a running instance."),
		forge.WithOperationID("restartInstance"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/scale", a.scaleInstance,
		forge.WithSummary("Scale instance"),
		forge.WithDescription("Adjusts CPU, memory, or replica count."),
		forge.WithOperationID("scaleInstance"),
		forge.WithRequestSchema(ScaleInstanceRequest{}),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/suspend", a.suspendInstance,
		forge.WithSummary("Suspend instance"),
		forge.WithDescription("Suspends an instance with a reason."),
		forge.WithOperationID("suspendInstance"),
		forge.WithRequestSchema(SuspendInstanceRequest{}),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/unsuspend", a.unsuspendInstance,
		forge.WithSummary("Unsuspend instance"),
		forge.WithDescription("Resumes a suspended instance."),
		forge.WithOperationID("unsuspendInstance"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerDeployRoutes registers all deployment and release routes.
func (a *API) registerDeployRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "deployments")

	g.POST("/instances/:instanceId/deploy", a.deployInstance,
		forge.WithSummary("Deploy to instance"),
		forge.WithDescription("Creates a new deployment for an instance."),
		forge.WithOperationID("deployInstance"),
		forge.WithRequestSchema(DeployAPIRequest{}),
		forge.WithCreatedResponse(deploy.Deployment{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/deployments", a.listDeployments,
		forge.WithSummary("List deployments"),
		forge.WithDescription("Returns a paginated list of deployments for an instance."),
		forge.WithOperationID("listDeployments"),
		forge.WithRequestSchema(ListDeploymentsRequest{}),
		forge.WithPaginatedResponse(deploy.Deployment{}, http.StatusOK),
		forge.WithErrorResponses(),
	)

	g.GET("/deployments/:deploymentId", a.getDeployment,
		forge.WithSummary("Get deployment"),
		forge.WithDescription("Returns details of a specific deployment."),
		forge.WithOperationID("getDeployment"),
		forge.WithResponseSchema(http.StatusOK, "Deployment details", deploy.Deployment{}),
		forge.WithErrorResponses(),
	)

	g.POST("/deployments/:deploymentId/cancel", a.cancelDeployment,
		forge.WithSummary("Cancel deployment"),
		forge.WithDescription("Cancels an in-progress deployment."),
		forge.WithOperationID("cancelDeployment"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/rollback", a.rollback,
		forge.WithSummary("Rollback instance"),
		forge.WithDescription("Rolls back an instance to a previous release."),
		forge.WithOperationID("rollbackInstance"),
		forge.WithRequestSchema(RollbackRequest{}),
		forge.WithCreatedResponse(deploy.Deployment{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/releases", a.listReleases,
		forge.WithSummary("List releases"),
		forge.WithDescription("Returns a paginated list of releases for an instance."),
		forge.WithOperationID("listReleases"),
		forge.WithRequestSchema(ListReleasesRequest{}),
		forge.WithPaginatedResponse(deploy.Release{}, http.StatusOK),
		forge.WithErrorResponses(),
	)

	g.GET("/releases/:releaseId", a.getRelease,
		forge.WithSummary("Get release"),
		forge.WithDescription("Returns details of a specific release."),
		forge.WithOperationID("getRelease"),
		forge.WithResponseSchema(http.StatusOK, "Release details", deploy.Release{}),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerHealthRoutes registers all health check routes.
func (a *API) registerHealthRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "health")

	g.POST("/instances/:instanceId/health/checks", a.configureHealthCheck,
		forge.WithSummary("Configure health check"),
		forge.WithDescription("Adds or updates a health check for an instance."),
		forge.WithOperationID("configureHealthCheck"),
		forge.WithRequestSchema(ConfigureHealthCheckAPIRequest{}),
		forge.WithCreatedResponse(health.HealthCheck{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/health", a.getInstanceHealth,
		forge.WithSummary("Get instance health"),
		forge.WithDescription("Returns the aggregate health status of an instance."),
		forge.WithOperationID("getInstanceHealth"),
		forge.WithResponseSchema(http.StatusOK, "Instance health", health.InstanceHealth{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/health/checks", a.listHealthChecks,
		forge.WithSummary("List health checks"),
		forge.WithDescription("Returns all health checks configured for an instance."),
		forge.WithOperationID("listHealthChecks"),
		forge.WithResponseSchema(http.StatusOK, "Health checks", []health.HealthCheck{}),
		forge.WithErrorResponses(),
	)

	g.POST("/health/checks/:checkID/run", a.runHealthCheck,
		forge.WithSummary("Run health check"),
		forge.WithDescription("Runs a specific health check immediately."),
		forge.WithOperationID("runHealthCheck"),
		forge.WithResponseSchema(http.StatusOK, "Health check result", health.HealthResult{}),
		forge.WithErrorResponses(),
	)

	g.DELETE("/health/checks/:checkID", a.removeHealthCheck,
		forge.WithSummary("Remove health check"),
		forge.WithDescription("Removes a health check configuration."),
		forge.WithOperationID("removeHealthCheck"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerTelemetryRoutes registers all telemetry and observability routes.
func (a *API) registerTelemetryRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "telemetry")

	g.GET("/instances/:instanceId/metrics", a.queryMetrics,
		forge.WithSummary("Query metrics"),
		forge.WithDescription("Returns metric data points for an instance."),
		forge.WithOperationID("queryMetrics"),
		forge.WithResponseSchema(http.StatusOK, "Metric points", []telemetry.Metric{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/logs", a.queryLogs,
		forge.WithSummary("Query logs"),
		forge.WithDescription("Returns log entries for an instance."),
		forge.WithOperationID("queryLogs"),
		forge.WithResponseSchema(http.StatusOK, "Log entries", []telemetry.LogEntry{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/traces", a.queryTraces,
		forge.WithSummary("Query traces"),
		forge.WithDescription("Returns trace spans for an instance."),
		forge.WithOperationID("queryTraces"),
		forge.WithResponseSchema(http.StatusOK, "Trace spans", []telemetry.Trace{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/resources", a.getResources,
		forge.WithSummary("Get resources"),
		forge.WithDescription("Returns the current resource snapshot for an instance."),
		forge.WithOperationID("getResources"),
		forge.WithResponseSchema(http.StatusOK, "Resource snapshot", telemetry.ResourceSnapshot{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/dashboard", a.getDashboard,
		forge.WithSummary("Get dashboard"),
		forge.WithDescription("Returns the telemetry dashboard for an instance."),
		forge.WithOperationID("getDashboard"),
		forge.WithResponseSchema(http.StatusOK, "Dashboard data", telemetry.DashboardData{}),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerNetworkRoutes registers all network, domain, and route management routes.
func (a *API) registerNetworkRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "network")

	g.POST("/instances/:instanceId/domains", a.addDomain,
		forge.WithSummary("Add domain"),
		forge.WithDescription("Registers a custom domain for an instance."),
		forge.WithOperationID("addDomain"),
		forge.WithRequestSchema(AddDomainAPIRequest{}),
		forge.WithCreatedResponse(network.Domain{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/domains", a.listDomains,
		forge.WithSummary("List domains"),
		forge.WithDescription("Returns all domains for an instance."),
		forge.WithOperationID("listDomains"),
		forge.WithResponseSchema(http.StatusOK, "Domain list", []network.Domain{}),
		forge.WithErrorResponses(),
	)

	g.POST("/domains/:domainId/verify", a.verifyDomain,
		forge.WithSummary("Verify domain"),
		forge.WithDescription("Confirms DNS ownership of a domain."),
		forge.WithOperationID("verifyDomain"),
		forge.WithResponseSchema(http.StatusOK, "Verified domain", network.Domain{}),
		forge.WithErrorResponses(),
	)

	g.DELETE("/domains/:domainId", a.removeDomain,
		forge.WithSummary("Remove domain"),
		forge.WithDescription("Removes a custom domain."),
		forge.WithOperationID("removeDomain"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/instances/:instanceId/routes", a.addRoute,
		forge.WithSummary("Add route"),
		forge.WithDescription("Creates a traffic route to an instance."),
		forge.WithOperationID("addRoute"),
		forge.WithRequestSchema(AddRouteAPIRequest{}),
		forge.WithCreatedResponse(network.Route{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/routes", a.listRoutes,
		forge.WithSummary("List routes"),
		forge.WithDescription("Returns all routes for an instance."),
		forge.WithOperationID("listRoutes"),
		forge.WithResponseSchema(http.StatusOK, "Route list", []network.Route{}),
		forge.WithErrorResponses(),
	)

	g.PATCH("/routes/:routeId", a.updateRoute,
		forge.WithSummary("Update route"),
		forge.WithDescription("Modifies an existing route."),
		forge.WithOperationID("updateRoute"),
		forge.WithRequestSchema(UpdateRouteAPIRequest{}),
		forge.WithResponseSchema(http.StatusOK, "Updated route", network.Route{}),
		forge.WithErrorResponses(),
	)

	g.DELETE("/routes/:routeId", a.removeRoute,
		forge.WithSummary("Remove route"),
		forge.WithDescription("Removes a traffic route."),
		forge.WithOperationID("removeRoute"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/domains/:domainId/cert", a.provisionCert,
		forge.WithSummary("Provision certificate"),
		forge.WithDescription("Obtains or renews a TLS certificate for a domain."),
		forge.WithOperationID("provisionCert"),
		forge.WithCreatedResponse(network.Certificate{}),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerSecretsRoutes registers all secret management routes.
func (a *API) registerSecretsRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1", "secrets")

	g.POST("/instances/:instanceId/secrets", a.setSecret,
		forge.WithSummary("Set secret"),
		forge.WithDescription("Creates or updates a secret for an instance."),
		forge.WithOperationID("setSecret"),
		forge.WithRequestSchema(SetSecretAPIRequest{}),
		forge.WithCreatedResponse(secrets.Secret{}),
		forge.WithErrorResponses(),
	)

	g.GET("/instances/:instanceId/secrets", a.listSecrets,
		forge.WithSummary("List secrets"),
		forge.WithDescription("Returns all secrets for an instance (metadata only)."),
		forge.WithOperationID("listSecrets"),
		forge.WithResponseSchema(http.StatusOK, "Secret list", []secrets.Secret{}),
		forge.WithErrorResponses(),
	)

	g.DELETE("/instances/:instanceId/secrets/:key", a.deleteSecret,
		forge.WithSummary("Delete secret"),
		forge.WithDescription("Removes a secret from an instance."),
		forge.WithOperationID("deleteSecret"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	return g.err()
}

// registerAdminRoutes registers all admin, tenant, and audit routes.
func (a *API) registerAdminRoutes(router forge.Router) error {
	g := newRouteGroup(router, "/v1/admin", "admin")

	g.GET("/stats", a.systemStats,
		forge.WithSummary("System stats"),
		forge.WithDescription("Returns aggregate system statistics."),
		forge.WithOperationID("systemStats"),
		forge.WithResponseSchema(http.StatusOK, "System statistics", admin.SystemStats{}),
		forge.WithErrorResponses(),
	)

	g.GET("/providers", a.listProviders,
		forge.WithSummary("List providers"),
		forge.WithDescription("Returns all registered infrastructure providers."),
		forge.WithOperationID("listProviders"),
		forge.WithResponseSchema(http.StatusOK, "Provider list", []admin.ProviderStatus{}),
		forge.WithErrorResponses(),
	)

	g.POST("/tenants", a.createTenant,
		forge.WithSummary("Create tenant"),
		forge.WithDescription("Creates a new tenant."),
		forge.WithOperationID("createTenant"),
		forge.WithRequestSchema(CreateTenantAPIRequest{}),
		forge.WithCreatedResponse(admin.Tenant{}),
		forge.WithErrorResponses(),
	)

	g.GET("/tenants", a.listTenants,
		forge.WithSummary("List tenants"),
		forge.WithDescription("Returns a paginated list of tenants."),
		forge.WithOperationID("listTenants"),
		forge.WithRequestSchema(ListTenantsAPIRequest{}),
		forge.WithPaginatedResponse(admin.Tenant{}, http.StatusOK),
		forge.WithErrorResponses(),
	)

	g.GET("/tenants/:tenantId", a.getTenant,
		forge.WithSummary("Get tenant"),
		forge.WithDescription("Returns details of a specific tenant."),
		forge.WithOperationID("getTenant"),
		forge.WithResponseSchema(http.StatusOK, "Tenant details", admin.Tenant{}),
		forge.WithErrorResponses(),
	)

	g.PATCH("/tenants/:tenantId", a.updateTenant,
		forge.WithSummary("Update tenant"),
		forge.WithDescription("Updates mutable fields of a tenant."),
		forge.WithOperationID("updateTenant"),
		forge.WithRequestSchema(UpdateTenantAPIRequest{}),
		forge.WithResponseSchema(http.StatusOK, "Updated tenant", admin.Tenant{}),
		forge.WithErrorResponses(),
	)

	g.POST("/tenants/:tenantId/suspend", a.suspendTenant,
		forge.WithSummary("Suspend tenant"),
		forge.WithDescription("Suspends a tenant with a reason."),
		forge.WithOperationID("suspendTenant"),
		forge.WithRequestSchema(SuspendTenantAPIRequest{}),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/tenants/:tenantId/unsuspend", a.unsuspendTenant,
		forge.WithSummary("Unsuspend tenant"),
		forge.WithDescription("Resumes a suspended tenant."),
		forge.WithOperationID("unsuspendTenant"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.DELETE("/tenants/:tenantId", a.deleteTenant,
		forge.WithSummary("Delete tenant"),
		forge.WithDescription("Permanently deletes a tenant."),
		forge.WithOperationID("deleteTenant"),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.GET("/tenants/:tenantId/quota", a.getQuota,
		forge.WithSummary("Get quota"),
		forge.WithDescription("Returns the quota and usage for a tenant."),
		forge.WithOperationID("getQuota"),
		forge.WithResponseSchema(http.StatusOK, "Quota usage", admin.QuotaUsage{}),
		forge.WithErrorResponses(),
	)

	g.PUT("/tenants/:tenantId/quota", a.setQuota,
		forge.WithSummary("Set quota"),
		forge.WithDescription("Sets the resource quota for a tenant."),
		forge.WithOperationID("setQuota"),
		forge.WithRequestSchema(SetQuotaAPIRequest{}),
		forge.WithNoContentResponse(),
		forge.WithErrorResponses(),
	)

	g.POST("/audit", a.queryAuditLog,
		forge.WithSummary("Query audit log"),
		forge.WithDescription("Searches the audit log with filters."),
		forge.WithOperationID("queryAuditLog"),
		forge.WithRequestSchema(QueryAuditLogAPIRequest{}),
		forge.WithResponseSchema(http.StatusOK, "Audit log results", admin.AuditResult{}),
		forge.WithErrorResponses(),
	)

	return g.err()
}
