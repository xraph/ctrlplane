package admin

import (
	"context"
	"time"
)

// Service is the admin management interface for system and tenant operations.
type Service interface {
	// CreateTenant creates a new tenant.
	CreateTenant(ctx context.Context, req CreateTenantRequest) (*Tenant, error)

	// GetTenant returns a tenant by ID. Callers outside the tenant need
	// system:admin.
	GetTenant(ctx context.Context, tenantID string) (*Tenant, error)

	// GetTenantByExternalID returns a tenant by its ExternalID — the
	// foreign-key field that callers use to link a ctrlplane tenant to
	// an entity in another system (e.g. an Authsome organization).
	// Callers outside the tenant need system:admin. Returns ErrNotFound
	// when no tenant carries the given external ID.
	GetTenantByExternalID(ctx context.Context, externalID string) (*Tenant, error)

	// ListTenants returns tenants with optional filtering.
	ListTenants(ctx context.Context, opts ListTenantsOptions) (*TenantListResult, error)

	// UpdateTenant modifies a tenant. Callers outside the tenant need
	// system:admin, and so does any request that sets Plan.
	UpdateTenant(ctx context.Context, tenantID string, req UpdateTenantRequest) (*Tenant, error)

	// SuspendTenant suspends a tenant with a reason.
	SuspendTenant(ctx context.Context, tenantID string, reason string) error

	// UnsuspendTenant restores a suspended tenant.
	UnsuspendTenant(ctx context.Context, tenantID string) error

	// DeleteTenant removes a tenant.
	DeleteTenant(ctx context.Context, tenantID string) error

	// GetQuota returns quota usage for a tenant. Callers outside the
	// tenant need system:admin.
	GetQuota(ctx context.Context, tenantID string) (*QuotaUsage, error)

	// SetQuota updates quota limits for a tenant.
	SetQuota(ctx context.Context, tenantID string, quota Quota) error

	// SystemStats returns system-wide statistics.
	SystemStats(ctx context.Context) (*SystemStats, error)

	// ListProviders returns status of all registered providers.
	ListProviders(ctx context.Context) ([]ProviderStatus, error)

	// TestProviderHealth runs a health check against a specific provider.
	TestProviderHealth(ctx context.Context, providerName string) (*ProviderHealthResult, error)

	// QueryAuditLog queries the audit log. Without system:admin the query
	// is limited to the caller's own tenant, and naming another is refused.
	QueryAuditLog(ctx context.Context, opts AuditQuery) (*AuditResult, error)
}

// ProviderHealthResult holds the result of a provider health test.
type ProviderHealthResult struct {
	Name      string        `db:"name"       json:"name"`
	Healthy   bool          `db:"healthy"    json:"healthy"`
	Message   string        `db:"message"    json:"message"`
	Latency   time.Duration `db:"latency"    json:"latency"`
	CheckedAt time.Time     `db:"checked_at" json:"checked_at"`
}

// CreateTenantRequest holds the parameters for creating a tenant.
type CreateTenantRequest struct {
	Name       string            `json:"name"                  validate:"required"`
	Plan       string            `default:"free"               json:"plan"`
	ExternalID string            `json:"external_id,omitempty"`
	Quota      *Quota            `json:"quota,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// UpdateTenantRequest holds the parameters for updating a tenant.
type UpdateTenantRequest struct {
	Name     *string           `json:"name,omitempty"`
	Plan     *string           `json:"plan,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// ListTenantsOptions configures tenant listing.
type ListTenantsOptions struct {
	Status string `json:"status,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// TenantListResult holds a page of tenants.
type TenantListResult struct {
	Items      []*Tenant `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty"`
	Total      int       `json:"total"`
}

// SystemStats holds system-wide statistics.
type SystemStats struct {
	TotalTenants     int `json:"total_tenants"`
	ActiveTenants    int `json:"active_tenants"`
	TotalInstances   int `json:"total_instances"`
	RunningInstances int `json:"running_instances"`
	TotalProviders   int `json:"total_providers"`
	HealthyProviders int `json:"healthy_providers"`
}

// ProviderStatus describes the operational status of a provider.
// Location is propagated from provider.ProviderInfo when the driver
// reports it; nil when the provider doesn't have a meaningful
// geographic identity.
type ProviderStatus struct {
	// Key is the registry key the provider was registered under. Pass it
	// to TestProviderHealth and use it as an instance's provider_name.
	Key          string            `json:"key,omitempty"`
	Name         string            `json:"name"`
	Region       string            `json:"region"`
	Location     *ProviderLocation `json:"location,omitempty"`
	Healthy      bool              `json:"healthy"`
	Instances    int               `json:"instances"`
	Capabilities []string          `json:"capabilities"`
}

// ProviderLocation mirrors provider.Location at the admin layer so
// callers don't need to import the provider package just to read a
// provider's location.
type ProviderLocation struct {
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
	Country   string  `json:"country,omitempty"`
	City      string  `json:"city,omitempty"`
}

// AuditQuery configures an audit log query.
type AuditQuery struct {
	TenantID string    `json:"tenant_id,omitempty"`
	ActorID  string    `json:"actor_id,omitempty"`
	Resource string    `json:"resource,omitempty"`
	Action   string    `json:"action,omitempty"`
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
	Limit    int       `json:"limit"`
}

// AuditResult holds a page of audit entries.
type AuditResult struct {
	Items      []AuditEntry `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
	Total      int          `json:"total"`
}
