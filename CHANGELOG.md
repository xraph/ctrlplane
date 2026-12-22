# Changelog

## Unreleased

### Security

These calls checked that the caller was signed in, or checked nothing, but not that the data belonged to the caller's tenant. v1.8.3 is affected; earlier releases have not been checked.

- `admin`: `GetTenant`, `UpdateTenant` and `GetQuota` now need the caller to be in that tenant or to have `system:admin`. Anyone else gets `ErrForbidden` (HTTP 403), whether or not the tenant exists.
- `admin`: `GetTenantByExternalID` now has the same limit. It also accepts a caller whose claims carry that external ID as their tenant. Before, any signed-in caller could look up any tenant this way.
- `admin`: setting `Plan` in `UpdateTenant` needs `system:admin`, even for the caller's own tenant.
- `admin`: `QueryAuditLog` returns only the caller's own tenant unless they have `system:admin`. Before, any caller could read every tenant's entries.
- `telemetry`: `QueryMetrics`, `QueryLogs` and `QueryTraces` now need claims and return only rows stamped with the caller's tenant.
- `workload` and `instance`: reads by a caller with no tenant and no `system:admin` return `ErrForbidden`. Before, every workload store, and the Mongo instance store, treated the empty tenant as all tenants.
- HTTP: `/v1/instances/{id}/usage`, `/usage/range`, `/usage/stream` and `/health/stream` check that the caller's tenant owns the instance. So do the routes that add a domain, route, health check or secret to an instance.

### Upgrading

- The tenant in the claims must be the Ctrlplane tenant ID. If your `auth.Provider` puts an external organization ID there, members can no longer call `GetTenant` or `GetQuota` for themselves. They can still resolve their own tenant with `GetTenantByExternalID`; for the rest, call as a system admin.
- Services that look up tenants on behalf of users with `GetTenantByExternalID` must check membership themselves and call as a system admin.
- Set `TenantID` on the telemetry you push. Rows without it are visible to system admins only.
- Code that calls the telemetry queries from a background job must put claims in the context.

### Added

- `auth.RequireTenantScope` and `auth.RequireTenantAccess`, the checks used above.
