package api

import (
	"time"

	"github.com/xraph/ctrlplane/admin"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/vars"
)

// Do not embed a service struct in a request here. Forge reads the body only
// when the request struct itself has a field with a json tag; it does not look
// inside embedded structs, so their fields would silently stay empty. Repeat
// the fields and map them in the handler, or, when nothing comes from the
// path, define the request as the service type.

// ---------------------------------------------------------------------------
// Instance requests
// ---------------------------------------------------------------------------

// CreateInstanceRequest binds the body for POST /v1/instances.
//
// Source is a pointer because its type field is required: as a plain struct
// it would be validated, and refused, when the caller sends services instead.
type CreateInstanceRequest struct {
	Name           string                     `description:"Instance name"                                  json:"name"                      validate:"required"`
	DatacenterID   id.ID                      `description:"Datacenter to place the instance in"            json:"datacenter_id,omitzero"`
	ProviderName   string                     `description:"Provider to use when no datacenter is given"    json:"provider_name,omitempty"`
	Region         string                     `description:"Provider region"                                json:"region,omitempty"`
	Kind           provider.WorkloadKind      `description:"Workload kind"                                  json:"kind,omitempty"`
	Services       []provider.ServiceSpec     `description:"Services to run"                                json:"services,omitempty"`
	Labels         map[string]string          `description:"Instance labels"                                json:"labels,omitempty"`
	Source         *provider.DeploymentSource `description:"Deployment source, when not a list of services" json:"source,omitempty"`
	Variables      []vars.Definition          `description:"Variables the source declares"                  json:"variables,omitempty"`
	VariableValues map[string]any             `description:"Values for the declared variables"              json:"variable_values,omitempty"`
}

// ListInstancesRequest binds query parameters for GET /v1/instances.
type ListInstancesRequest struct {
	State    string `description:"Filter by instance state" query:"state"`
	Label    string `description:"Filter by label"          query:"label"`
	Provider string `description:"Filter by provider"       query:"provider"`
	Cursor   string `description:"Pagination cursor"        query:"cursor"`
	Limit    int    `description:"Page size (default 20)"   query:"limit"`
}

// GetInstanceRequest binds the path for GET /v1/instances/:instanceId.
type GetInstanceRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// UpdateInstanceRequest binds path + body for PATCH /v1/instances/:instanceId.
type UpdateInstanceRequest struct {
	InstanceID id.ID                  `description:"Instance identifier"       path:"instanceId"`
	Name       *string                `description:"Instance name"             json:"name,omitempty"`
	Services   []provider.ServiceSpec `description:"Replaces the service list" json:"services,omitempty"`
	Labels     map[string]string      `description:"Replaces the labels"       json:"labels,omitempty"`
}

// DeleteInstanceRequest binds the path for DELETE /v1/instances/:instanceId.
type DeleteInstanceRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// InstanceActionRequest binds the path for action endpoints (start, stop, restart, unsuspend).
type InstanceActionRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// ScaleInstanceRequest binds path + body for POST /v1/instances/:instanceId/scale.
type ScaleInstanceRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
	CPUMillis  *int  `description:"CPU in millicores"   json:"cpu_millis,omitempty"`
	MemoryMB   *int  `description:"Memory in megabytes" json:"memory_mb,omitempty"`
	Replicas   *int  `description:"Replica count"       json:"replicas,omitempty"`
}

// SuspendInstanceRequest binds path + body for POST /v1/instances/:instanceId/suspend.
type SuspendInstanceRequest struct {
	InstanceID id.ID  `description:"Instance identifier" path:"instanceId"`
	Reason     string `description:"Suspension reason"   json:"reason"`
}

// ---------------------------------------------------------------------------
// Deploy requests
// ---------------------------------------------------------------------------

// DeployAPIRequest binds path + body for POST /v1/instances/:instanceId/deploy.
// Services lists only services being changed in this rollout — services
// not listed inherit their snapshot from the prior Release.
type DeployAPIRequest struct {
	InstanceID id.ID                        `description:"Instance identifier"     path:"instanceId"`
	Services   []provider.ServiceDeploySpec `description:"Per-service deploy spec" json:"services"             validate:"required,min=1"`
	Strategy   string                       `description:"Deploy strategy"         json:"strategy,omitempty"`
	Notes      string                       `description:"Deploy notes"            json:"notes,omitempty"`
	CommitSHA  string                       `description:"Git commit SHA"          json:"commit_sha,omitempty"`
}

// ListDeploymentsRequest binds path + query for GET /v1/instances/:instanceId/deployments.
type ListDeploymentsRequest struct {
	InstanceID id.ID  `description:"Instance identifier"    path:"instanceId"`
	Cursor     string `description:"Pagination cursor"      query:"cursor"`
	Limit      int    `description:"Page size (default 20)" query:"limit"`
}

// GetDeploymentRequest binds the path for GET /v1/deployments/:deploymentId.
type GetDeploymentRequest struct {
	DeploymentID id.ID `description:"Deployment identifier" path:"deploymentId"`
}

// CancelDeploymentRequest binds the path for POST /v1/deployments/:deploymentId/cancel.
type CancelDeploymentRequest struct {
	DeploymentID id.ID `description:"Deployment identifier" path:"deploymentId"`
}

// RollbackRequest binds path + body for POST /v1/instances/:instanceId/rollback.
type RollbackRequest struct {
	InstanceID id.ID `description:"Instance identifier"    path:"instanceId"`
	ReleaseID  id.ID `description:"Release to rollback to" json:"release_id"`
}

// ListReleasesRequest binds path + query for GET /v1/instances/:instanceId/releases.
type ListReleasesRequest struct {
	InstanceID id.ID  `description:"Instance identifier"    path:"instanceId"`
	Cursor     string `description:"Pagination cursor"      query:"cursor"`
	Limit      int    `description:"Page size (default 20)" query:"limit"`
}

// GetReleaseRequest binds the path for GET /v1/releases/:releaseID.
type GetReleaseRequest struct {
	ReleaseID id.ID `description:"Release identifier" path:"releaseID"`
}

// ---------------------------------------------------------------------------
// Health requests
// ---------------------------------------------------------------------------

// ConfigureHealthCheckAPIRequest binds path + body for POST /v1/instances/:instanceId/health/checks.
// Body fields are replicated because health.ConfigureRequest has a conflicting
// InstanceID json tag.
type ConfigureHealthCheckAPIRequest struct {
	InstanceID id.ID         `description:"Instance identifier"                   path:"instanceId"`
	Name       string        `description:"Health check name"                     json:"name"`
	Type       string        `description:"Check type (http, tcp, grpc, command)" json:"type"`
	Target     string        `description:"Check target (URL, host:port, etc.)"   json:"target"`
	Interval   time.Duration `description:"Check interval"                        json:"interval"`
	Timeout    time.Duration `description:"Check timeout"                         json:"timeout"`
	Retries    int           `description:"Number of retries"                     json:"retries"`
}

// GetInstanceHealthRequest binds the path for GET /v1/instances/:instanceId/health.
type GetInstanceHealthRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// ListHealthChecksRequest binds the path for GET /v1/instances/:instanceId/health/checks.
type ListHealthChecksRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// RunHealthCheckRequest binds the path for POST /v1/health/checks/:checkId/run.
type RunHealthCheckRequest struct {
	CheckID id.ID `description:"Health check identifier" path:"checkId"`
}

// RemoveHealthCheckRequest binds the path for DELETE /v1/health/checks/:checkId.
type RemoveHealthCheckRequest struct {
	CheckID id.ID `description:"Health check identifier" path:"checkId"`
}

// ---------------------------------------------------------------------------
// Telemetry requests
// ---------------------------------------------------------------------------

// InstanceTelemetryRequest binds the path for GET telemetry endpoints.
type InstanceTelemetryRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// ---------------------------------------------------------------------------
// Network requests
// ---------------------------------------------------------------------------

// AddDomainAPIRequest binds path + body for POST /v1/instances/:instanceId/domains.
// Body fields are replicated because network.AddDomainRequest has a conflicting
// InstanceID json tag.
type AddDomainAPIRequest struct {
	InstanceID id.ID  `description:"Instance identifier"         path:"instanceId"`
	Hostname   string `description:"Fully-qualified domain name" json:"hostname"`
	TLSEnabled bool   `description:"Enable TLS for this domain"  json:"tls_enabled"`
}

// ListDomainsRequest binds the path for GET /v1/instances/:instanceId/domains.
type ListDomainsRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// VerifyDomainRequest binds the path for POST /v1/domains/:domainId/verify.
type VerifyDomainRequest struct {
	DomainID id.ID `description:"Domain identifier" path:"domainId"`
}

// RemoveDomainRequest binds the path for DELETE /v1/domains/:domainId.
type RemoveDomainRequest struct {
	DomainID id.ID `description:"Domain identifier" path:"domainId"`
}

// AddRouteAPIRequest binds path + body for POST /v1/instances/:instanceId/routes.
// Body fields are replicated because network.AddRouteRequest has a conflicting
// InstanceID json tag.
type AddRouteAPIRequest struct {
	InstanceID        id.ID  `description:"Instance identifier"                        path:"instanceId"`
	ServiceName       string `description:"Target service in a multi-service instance" json:"service_name"`
	Hostname          string `description:"Host the route is scoped to"                json:"hostname"`
	Path              string `description:"Route path pattern"                         json:"path"`
	Port              int    `description:"Target port"                                json:"port"`
	Protocol          string `description:"Protocol (http, grpc)"                      json:"protocol"`
	Weight            int    `description:"Traffic weight (0-100)"                     json:"weight"`
	StripPrefix       bool   `description:"Strip path prefix"                          json:"strip_prefix"`
	RewriteRedirects  bool   `description:"Rewrite Location headers onto the prefix"   json:"rewrite_redirects"`
	RewriteCookiePath bool   `description:"Rewrite Set-Cookie paths onto the prefix"   json:"rewrite_cookie_path"`
	UpstreamOrigin    string `description:"Absolute upstream origin (scheme://host)"   json:"upstream_origin"`

	// TLSVerify stays a pointer all the way through the API layer: the
	// zero value of the flag is true, so collapsing it to a bool here
	// would turn an omitted key into an explicit "false" and silently
	// disable certificate verification. AddRoute reads nil as true.
	TLSVerify *bool `description:"Verify upstream TLS (defaults to true)" json:"tls_verify"`
}

// ListRoutesRequest binds the path for GET /v1/instances/:instanceId/routes.
type ListRoutesRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// UpdateRouteAPIRequest binds path + body for PATCH /v1/routes/:routeId.
type UpdateRouteAPIRequest struct {
	RouteID           id.ID   `description:"Route identifier"                              path:"routeId"`
	ServiceName       *string `description:"Target service in a multi-service instance"    json:"service_name,omitempty"`
	Hostname          *string `description:"Host the route is scoped to (empty clears it)" json:"hostname,omitempty"`
	Path              *string `description:"Route path pattern"                            json:"path,omitempty"`
	Weight            *int    `description:"Traffic weight"                                json:"weight,omitempty"`
	StripPrefix       *bool   `description:"Strip path prefix"                             json:"strip_prefix,omitempty"`
	RewriteRedirects  *bool   `description:"Rewrite Location headers onto the prefix"      json:"rewrite_redirects,omitempty"`
	RewriteCookiePath *bool   `description:"Rewrite Set-Cookie paths onto the prefix"      json:"rewrite_cookie_path,omitempty"`
	UpstreamOrigin    *string `description:"Absolute upstream origin (empty clears it)"    json:"upstream_origin,omitempty"`
	TLSVerify         *bool   `description:"Verify upstream TLS"                           json:"tls_verify,omitempty"`
}

// RemoveRouteRequest binds the path for DELETE /v1/routes/:routeId.
type RemoveRouteRequest struct {
	RouteID id.ID `description:"Route identifier" path:"routeId"`
}

// ProvisionCertRequest binds the path for POST /v1/domains/:domainId/cert.
type ProvisionCertRequest struct {
	DomainID id.ID `description:"Domain identifier" path:"domainId"`
}

// ---------------------------------------------------------------------------
// Secrets requests
// ---------------------------------------------------------------------------

// SetSecretAPIRequest binds path + body for POST /v1/instances/:instanceId/secrets.
// Body fields are replicated because secrets.SetRequest has a conflicting
// InstanceID json tag.
type SetSecretAPIRequest struct {
	InstanceID id.ID  `description:"Instance identifier"          path:"instanceId"`
	Key        string `description:"Secret key"                   json:"key"`
	Value      string `description:"Secret value"                 json:"value"`
	Type       string `description:"Secret type (env, file, tls)" json:"type"`
}

// ListSecretsRequest binds the path for GET /v1/instances/:instanceId/secrets.
type ListSecretsRequest struct {
	InstanceID id.ID `description:"Instance identifier" path:"instanceId"`
}

// DeleteSecretRequest binds the path for DELETE /v1/instances/:instanceId/secrets/:key.
type DeleteSecretRequest struct {
	InstanceID id.ID  `description:"Instance identifier" path:"instanceId"`
	Key        string `description:"Secret key"          path:"key"`
}

// ---------------------------------------------------------------------------
// Admin requests
// ---------------------------------------------------------------------------

// EmptyRequest is used for endpoints with no parameters.
type EmptyRequest struct{}

// CreateTenantAPIRequest binds the body for POST /v1/admin/tenants.
type CreateTenantAPIRequest admin.CreateTenantRequest

// ListTenantsAPIRequest binds query parameters for GET /v1/admin/tenants.
type ListTenantsAPIRequest struct {
	Status string `description:"Filter by tenant status" query:"status"`
	Cursor string `description:"Pagination cursor"       query:"cursor"`
	Limit  int    `description:"Page size (default 50)"  query:"limit"`
}

// TenantPathRequest binds the path for tenant endpoints.
type TenantPathRequest struct {
	TenantID string `description:"Tenant identifier" path:"tenantId"`
}

// UpdateTenantAPIRequest binds path + body for PATCH /v1/admin/tenants/:tenantId.
type UpdateTenantAPIRequest struct {
	TenantID string            `description:"Tenant identifier"         path:"tenantId"`
	Name     *string           `description:"Tenant name"               json:"name,omitempty"`
	Plan     *string           `description:"Plan (system admins only)" json:"plan,omitempty"`
	Metadata map[string]string `description:"Replaces the metadata"     json:"metadata,omitempty"`
}

// SuspendTenantAPIRequest binds path + body for POST /v1/admin/tenants/:tenantId/suspend.
type SuspendTenantAPIRequest struct {
	TenantID string `description:"Tenant identifier" path:"tenantId"`
	Reason   string `description:"Suspension reason" json:"reason"`
}

// SetQuotaAPIRequest binds path + body for PUT /v1/admin/tenants/:tenantId/quota.
type SetQuotaAPIRequest struct {
	TenantID     string `description:"Tenant identifier"         path:"tenantId"`
	MaxInstances int    `description:"Instance limit"            json:"max_instances"`
	MaxCPUMillis int    `description:"CPU limit in millicores"   json:"max_cpu_millis"`
	MaxMemoryMB  int    `description:"Memory limit in megabytes" json:"max_memory_mb"`
	MaxDiskMB    int    `description:"Disk limit in megabytes"   json:"max_disk_mb"`
	MaxDomains   int    `description:"Domain limit"              json:"max_domains"`
	MaxSecrets   int    `description:"Secret limit"              json:"max_secrets"`
}

// QueryAuditLogAPIRequest binds the body for POST /v1/admin/audit.
type QueryAuditLogAPIRequest admin.AuditQuery

// ---------------------------------------------------------------------------
// Compile-time assertions to keep provider import used.
// ---------------------------------------------------------------------------

var _ = provider.ResourceSpec{}
