# Changelog

## Unreleased

## v1.9.1

### Fixed

- `store/postgres`: activation through `NewWriterFloorExclusionAdmin` no longer refuses because a Postgres autovacuum worker is running in the database. Any other open session still refuses it.

## v1.9.0

### Security

These calls checked that the caller was signed in, or checked nothing, but not that the data belonged to the caller's tenant. v1.8.3 is affected; earlier releases have not been checked.

- `admin`: `GetTenant`, `UpdateTenant` and `GetQuota` now need the caller to be in that tenant or to have `system:admin`. Anyone else gets `ErrForbidden` (HTTP 403), whether or not the tenant exists.
- `admin`: `GetTenantByExternalID` now has the same limit. It also accepts a caller whose claims carry that external ID as their tenant. Before, any signed-in caller could look up any tenant this way.
- `admin`: setting `Plan` in `UpdateTenant` needs `system:admin`, even for the caller's own tenant.
- `admin`: `QueryAuditLog` returns only the caller's own tenant unless they have `system:admin`. Before, any caller could read every tenant's entries.
- `telemetry`: `QueryMetrics`, `QueryLogs` and `QueryTraces` now need claims and return only rows stamped with the caller's tenant.
- `workload` and `instance`: reads by a caller with no tenant and no `system:admin` return `ErrForbidden`. Before, every workload store, and the Mongo instance store, treated the empty tenant as all tenants.
- HTTP: `/v1/instances/{id}/usage`, `/usage/range`, `/usage/stream` and `/health/stream` check that the caller's tenant owns the instance. So do the routes that add a domain, route, health check or secret to an instance.

- Dependencies: Go 1.26.12, `golang.org/x/net` 0.64.0, OpenTelemetry 1.47.0, `klauspost/compress` 1.20.2 and `gobwas/ws` 1.6.0. They clear the 11 advisories that `govulncheck` found in code Ctrlplane calls.

### Upgrading

- Building needs Go 1.26.12 or later.
- The tenant in the claims must be the Ctrlplane tenant ID. If your `auth.Provider` puts an external organization ID there, members can no longer call `GetTenant` or `GetQuota` for themselves. They can still resolve their own tenant with `GetTenantByExternalID`; for the rest, call as a system admin.
- Services that look up tenants on behalf of users with `GetTenantByExternalID` must check membership themselves and call as a system admin.
- Set `TenantID` on the telemetry you push. Rows without it are visible to system admins only.
- Code that calls the telemetry queries from a background job must put claims in the context.
- `api.API.RegisterRoutes` and `extension.Extension.RegisterRoutes` return an error. Check it, or a route that cannot be registered goes unnoticed. `api.API.Handler` has no error to return and panics instead.
- `CreateInstanceRequest`, `UpdateInstanceRequest`, `ScaleInstanceRequest`, `CreateTenantAPIRequest`, `UpdateTenantAPIRequest`, `SetQuotaAPIRequest` and `QueryAuditLogAPIRequest` in `api` no longer embed the service request. Go code that builds them sets the fields directly.
- Check the quota of any tenant that had it set through `PUT /v1/admin/tenants/{id}/quota`: every limit was saved as `0`. Send the quota again to repair it.

### Added

- `auth.RequireTenantScope` and `auth.RequireTenantAccess`, the checks used above.

### Fixed

- HTTP: seven routes ignored their JSON body, because Forge does not bind a body into an embedded struct.
  - `POST /v1/admin/tenants` and `POST /v1/instances` always returned 400.
  - `PATCH /v1/admin/tenants/{id}`, `PATCH /v1/instances/{id}` and `POST /v1/instances/{id}/scale` reported success and changed nothing.
  - `PUT /v1/admin/tenants/{id}/quota` saved every limit as `0`.
  - `POST /v1/admin/audit` ignored its filter.
- HTTP: eight list routes were never registered and returned 404 or 405. They are `/v1/admin/providers` and, under `/v1/instances/{id}`, `/health/checks`, `/domains`, `/routes`, `/secrets`, `/metrics`, `/logs` and `/traces`. The instance lists return 404 for another tenant's instance, and `/v1/admin/providers` needs `system:admin`.
- A route that Forge refuses to register is now an error at startup. Before, the error was discarded and the route was missing.
