package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	gometrics "github.com/xraph/go-utils/metrics"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/trace"

	ctrlplane "github.com/xraph/ctrlplane"
	"github.com/xraph/ctrlplane/auth"
	"github.com/xraph/ctrlplane/event"
	"github.com/xraph/ctrlplane/id"
	"github.com/xraph/ctrlplane/instance"
	"github.com/xraph/ctrlplane/internal/obs"
	"github.com/xraph/ctrlplane/managed"
	"github.com/xraph/ctrlplane/network"
	"github.com/xraph/ctrlplane/provider"
	"github.com/xraph/ctrlplane/secrets"
)

// ProviderHealthGetter is the read surface admin needs to surface
// live provider reachability through ListProviders. The
// providerhealth.Cache type satisfies this interface; tests can
// stub it out with anything that returns the same shape.
//
// Defined here (instead of importing providerhealth.Cache directly)
// so admin doesn't depend on a sibling subsystem and so consumers
// can wire any health source they like.
type ProviderHealthGetter interface {
	Get(name string) (ProviderHealthSnapshot, bool)
}

// ProviderHealthSnapshot mirrors providerhealth.Status's read fields.
type ProviderHealthSnapshot struct {
	Healthy   bool
	Message   string
	CheckedAt time.Time
}

// service implements the Service interface.
type service struct {
	guard          *managed.Guard
	store          Store
	instStore      instance.Store
	netStore       network.Store
	secStore       secrets.Store
	providers      *provider.Registry
	events         event.Bus
	auth           auth.Provider
	providerHealth ProviderHealthGetter
	metrics        *obs.Metrics
}

// SetMetrics times provider health tests on m. A nil m records nothing.
// In a Forge app the ctrlplane extension passes app.Metrics() in for you.
func (s *service) SetMetrics(m gometrics.Metrics) {
	s.metrics = obs.NewMetrics(m)
}

// NewService creates a new admin service.
func NewService(
	store Store,
	instStore instance.Store,
	netStore network.Store,
	secStore secrets.Store,
	providers *provider.Registry,
	events event.Bus,
	auth auth.Provider,
) Service {
	return &service{
		guard:     managed.NewGuard(instStore),
		store:     store,
		instStore: instStore,
		netStore:  netStore,
		secStore:  secStore,
		providers: providers,
		events:    events,
		auth:      auth,
	}
}

// SetProviderHealth wires a live provider-health source into the
// admin service. Optional — when unset, ListProviders falls back
// to reporting Healthy=true for every registered provider (the
// pre-existing behavior). Wired by app.CtrlPlane.Start once the
// providerhealth cache is constructed.
func (s *service) SetProviderHealth(g ProviderHealthGetter) {
	s.providerHealth = g
}

// CreateTenant creates a new tenant.
func (s *service) CreateTenant(ctx context.Context, req CreateTenantRequest) (*Tenant, error) {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return nil, fmt.Errorf("create tenant: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return nil, fmt.Errorf("create tenant: %w", ctrlplane.ErrForbidden)
	}

	plan := req.Plan
	if plan == "" {
		plan = "free"
	}

	quota := defaultQuota()

	if req.Quota != nil {
		quota = *req.Quota
	}

	tenant := &Tenant{
		Entity:     ctrlplane.NewEntity(id.PrefixTenant),
		ExternalID: req.ExternalID,
		Name:       req.Name,
		Slug:       slugify(req.Name),
		Status:     TenantActive,
		Plan:       plan,
		Quota:      quota,
		Metadata:   req.Metadata,
	}

	if err := s.store.InsertTenant(ctx, tenant); err != nil {
		return nil, fmt.Errorf("create tenant: insert: %w", err)
	}

	// Fire-and-forget event.
	_ = s.events.Publish(ctx, event.NewEvent(event.TenantCreated, tenant.ID.String()).
		WithActor(claims.SubjectID).
		WithPayload(map[string]any{
			"tenant_name": tenant.Name,
			"plan":        tenant.Plan,
		}))

	return tenant, nil
}

// GetTenant returns a tenant by ID to its own members and system admins.
func (s *service) GetTenant(ctx context.Context, tenantID string) (*Tenant, error) {
	_, err := auth.RequireTenantAccess(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get tenant: %w", err)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get tenant: %w", err)
	}

	return tenant, nil
}

// GetTenantByExternalID returns a tenant by its ExternalID to its own members
// and system admins. A member's claims carry either the tenant ID or, when the
// auth provider works in external organization IDs, the ExternalID itself.
func (s *service) GetTenantByExternalID(ctx context.Context, externalID string) (*Tenant, error) {
	claims, err := auth.RequireTenantScope(ctx)
	if err != nil {
		return nil, fmt.Errorf("get tenant by external id: %w", err)
	}

	mayLookUp := claims.IsSystemAdmin() || claims.TenantID == externalID

	tenant, err := s.store.GetTenantByExternalID(ctx, externalID)
	if err != nil {
		// An outsider must not learn which external IDs are in use.
		if !mayLookUp && errors.Is(err, ctrlplane.ErrNotFound) {
			err = ctrlplane.ErrForbidden
		}

		return nil, fmt.Errorf("get tenant by external id: %w", err)
	}

	if !mayLookUp && claims.TenantID != tenant.ID.String() {
		return nil, fmt.Errorf("get tenant by external id: %w", ctrlplane.ErrForbidden)
	}

	return tenant, nil
}

// ListTenants returns tenants with optional filtering.
func (s *service) ListTenants(ctx context.Context, opts ListTenantsOptions) (*TenantListResult, error) {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return nil, fmt.Errorf("list tenants: %w", ctrlplane.ErrForbidden)
	}

	result, err := s.store.ListTenants(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}

	return result, nil
}

// UpdateTenant modifies a tenant. Its own members may change the name and
// metadata; only a system admin may change the plan.
func (s *service) UpdateTenant(ctx context.Context, tenantID string, req UpdateTenantRequest) (*Tenant, error) {
	claims, err := auth.RequireTenantAccess(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("update tenant: %w", err)
	}

	if req.Plan != nil && !claims.IsSystemAdmin() {
		return nil, fmt.Errorf("update tenant: change plan: %w", ctrlplane.ErrForbidden)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("update tenant: get: %w", err)
	}

	if req.Name != nil {
		tenant.Name = *req.Name
		tenant.Slug = slugify(*req.Name)
	}

	if req.Plan != nil {
		tenant.Plan = *req.Plan
	}

	if req.Metadata != nil {
		tenant.Metadata = req.Metadata
	}

	tenant.UpdatedAt = time.Now().UTC()

	if err := s.store.UpdateTenant(ctx, tenant); err != nil {
		return nil, fmt.Errorf("update tenant: %w", err)
	}

	return tenant, nil
}

// SuspendTenant suspends a tenant with a reason.
func (s *service) SuspendTenant(ctx context.Context, tenantID string, reason string) error {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return fmt.Errorf("suspend tenant: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return fmt.Errorf("suspend tenant: %w", ctrlplane.ErrForbidden)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("suspend tenant: get: %w", err)
	}

	now := time.Now().UTC()
	tenant.Status = TenantSuspended
	tenant.SuspendedAt = &now
	tenant.UpdatedAt = now

	if err := s.store.UpdateTenant(ctx, tenant); err != nil {
		return fmt.Errorf("suspend tenant: update: %w", err)
	}

	// Fire-and-forget event.
	_ = s.events.Publish(ctx, event.NewEvent(event.TenantSuspended, tenantID).
		WithActor(claims.SubjectID).
		WithPayload(map[string]any{
			"reason": reason,
		}))

	return nil
}

// UnsuspendTenant restores a suspended tenant.
func (s *service) UnsuspendTenant(ctx context.Context, tenantID string) error {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return fmt.Errorf("unsuspend tenant: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return fmt.Errorf("unsuspend tenant: %w", ctrlplane.ErrForbidden)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("unsuspend tenant: get: %w", err)
	}

	tenant.Status = TenantActive
	tenant.SuspendedAt = nil
	tenant.UpdatedAt = time.Now().UTC()

	if err := s.store.UpdateTenant(ctx, tenant); err != nil {
		return fmt.Errorf("unsuspend tenant: update: %w", err)
	}

	return nil
}

// DeleteTenant removes a tenant.
func (s *service) DeleteTenant(ctx context.Context, tenantID string) error {
	claims, err := auth.RequireAuthorized(ctx, s.auth, "tenants.delete", tenantID, tenantID)
	if err != nil {
		return fmt.Errorf("delete tenant: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return fmt.Errorf("delete tenant: %w", ctrlplane.ErrForbidden)
	}

	if err := s.guard.CheckTenant(ctx, tenantID); err != nil {
		return err
	}

	if err := s.store.DeleteTenant(ctx, tenantID); err != nil {
		return fmt.Errorf("delete tenant: %w", err)
	}

	// Fire-and-forget event.
	_ = s.events.Publish(ctx, event.NewEvent(event.TenantDeleted, tenantID).
		WithActor(claims.SubjectID))

	return nil
}

// GetQuota returns quota usage for a tenant to its own members and system
// admins.
func (s *service) GetQuota(ctx context.Context, tenantID string) (*QuotaUsage, error) {
	_, err := auth.RequireTenantAccess(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get quota: %w", err)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get quota: get tenant: %w", err)
	}

	instanceCount, err := s.instStore.CountByTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get quota: count instances: %w", err)
	}

	domainCount, err := s.netStore.CountDomainsByTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get quota: count domains: %w", err)
	}

	secretCount, err := s.secStore.CountSecretsByTenant(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("get quota: count secrets: %w", err)
	}

	return &QuotaUsage{
		Tenant: tenant,
		Quota:  tenant.Quota,
		Used: QuotaSnapshot{
			Instances: instanceCount,
			Domains:   domainCount,
			Secrets:   secretCount,
		},
	}, nil
}

// SetQuota updates quota limits for a tenant.
func (s *service) SetQuota(ctx context.Context, tenantID string, quota Quota) error {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return fmt.Errorf("set quota: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return fmt.Errorf("set quota: %w", ctrlplane.ErrForbidden)
	}

	tenant, err := s.store.GetTenant(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("set quota: get tenant: %w", err)
	}

	tenant.Quota = quota
	tenant.UpdatedAt = time.Now().UTC()

	if err := s.store.UpdateTenant(ctx, tenant); err != nil {
		return fmt.Errorf("set quota: update: %w", err)
	}

	return nil
}

// SystemStats returns system-wide statistics.
func (s *service) SystemStats(ctx context.Context) (*SystemStats, error) {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return nil, fmt.Errorf("system stats: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return nil, fmt.Errorf("system stats: %w", ctrlplane.ErrForbidden)
	}

	totalTenants, err := s.store.CountTenants(ctx)
	if err != nil {
		return nil, fmt.Errorf("system stats: count tenants: %w", err)
	}

	activeTenants, err := s.store.CountTenantsByStatus(ctx, TenantActive)
	if err != nil {
		return nil, fmt.Errorf("system stats: count active tenants: %w", err)
	}

	providerNames := s.providers.List()

	return &SystemStats{
		TotalTenants:   totalTenants,
		ActiveTenants:  activeTenants,
		TotalProviders: len(providerNames),
	}, nil
}

// ListProviders returns status of all registered providers.
func (s *service) ListProviders(ctx context.Context) ([]ProviderStatus, error) {
	_, err := auth.RequireClaims(ctx)
	if err != nil {
		return nil, fmt.Errorf("list providers: %w", err)
	}

	all := s.providers.All()
	statuses := make([]ProviderStatus, 0, len(all))

	for key, p := range all {
		info := p.Info()
		caps := p.Capabilities()

		capStrings := make([]string, 0, len(caps))

		for _, c := range caps {
			capStrings = append(capStrings, string(c))
		}

		var loc *ProviderLocation
		if info.Location != nil {
			loc = &ProviderLocation{
				Latitude:  info.Location.Latitude,
				Longitude: info.Location.Longitude,
				Country:   info.Location.Country,
				City:      info.Location.City,
			}
		}

		// Default to "healthy" when no live source is wired (matches
		// the pre-existing behavior). When the providerhealth cache
		// is attached, prefer its live read so the dashboard
		// reflects actual provider reachability.
		healthy := true

		if s.providerHealth != nil {
			// The cache is keyed by registry key, which can differ
			// from Info().Name when one provider type is registered
			// several times (one per cloud connection, say).
			if snap, ok := s.providerHealth.Get(key); ok {
				healthy = snap.Healthy
			} else {
				// Cache hasn't seen this provider yet (cold start
				// window). Be honest rather than optimistic.
				healthy = false
			}
		}

		statuses = append(statuses, ProviderStatus{
			Key:          key,
			Name:         info.Name,
			Region:       info.Region,
			Location:     loc,
			Healthy:      healthy,
			Capabilities: capStrings,
		})
	}

	return statuses, nil
}

// TestProviderHealth runs a health check against a specific provider.
func (s *service) TestProviderHealth(ctx context.Context, providerName string) (*ProviderHealthResult, error) {
	claims, err := auth.RequireClaims(ctx)
	if err != nil {
		return nil, fmt.Errorf("test provider health: %w", err)
	}

	if !claims.IsSystemAdmin() {
		return nil, fmt.Errorf("test provider health: %w", ctrlplane.ErrForbidden)
	}

	pctx, p, err := s.providers.Acquire(ctx, providerName)
	if err != nil {
		return nil, fmt.Errorf("test provider health: %w", err)
	}

	// If the provider implements HealthChecker, use it.
	if hc, ok := p.(provider.HealthChecker); ok {
		providerType := provider.TypeName(p)
		started := time.Now()

		hctx, span := obs.StartChild(baggage.ContextWithoutBaggage(pctx), "check provider health",
			trace.WithAttributes(obs.AttrProviderType.String(providerType)))
		status, healthErr := hc.HealthCheck(hctx)

		outcome := obs.HealthHealthy

		switch {
		case healthErr != nil:
			outcome = obs.ResultError

			obs.Fail(span, healthErr)
		case status != nil && !status.Healthy:
			outcome = obs.HealthUnhealthy

			obs.FailClass(span, "unhealthy")
		}

		span.SetAttributes(obs.AttrProviderHealthy.Bool(outcome == obs.HealthHealthy))
		span.End()
		s.metrics.ProviderHealthChecked(providerType, outcome, time.Since(started))

		result := &ProviderHealthResult{
			Name:      providerName,
			CheckedAt: time.Now().UTC(),
		}

		switch {
		case healthErr != nil:
			result.Message = healthErr.Error()
		default:
			result.Healthy = status.Healthy
			result.Message = status.Message
			result.Latency = status.Latency
			result.CheckedAt = status.CheckedAt
		}

		return result, nil
	}

	// Fall back to reporting healthy if no HealthChecker interface.
	return &ProviderHealthResult{
		Name:      providerName,
		Healthy:   true,
		Message:   "provider does not implement health checking",
		CheckedAt: time.Now().UTC(),
	}, nil
}

// QueryAuditLog queries the audit log. A tenant sees only its own entries;
// a system admin sees any tenant, or all of them with no TenantID filter.
func (s *service) QueryAuditLog(ctx context.Context, opts AuditQuery) (*AuditResult, error) {
	claims, err := auth.RequireTenantScope(ctx)
	if err != nil {
		return nil, fmt.Errorf("query audit log: %w", err)
	}

	if !claims.IsSystemAdmin() {
		if opts.TenantID != "" && opts.TenantID != claims.TenantID {
			return nil, fmt.Errorf("query audit log: %w", ctrlplane.ErrForbidden)
		}

		opts.TenantID = claims.TenantID
	}

	result, err := s.store.QueryAuditLog(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("query audit log: %w", err)
	}

	return result, nil
}

// slugify converts a name to a URL-friendly slug.
func slugify(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}

// defaultQuota returns the default quota for new tenants.
func defaultQuota() Quota {
	return Quota{
		MaxInstances: 5,
		MaxCPUMillis: 4000,
		MaxMemoryMB:  8192,
		MaxDiskMB:    20480,
		MaxDomains:   10,
		MaxSecrets:   50,
	}
}
