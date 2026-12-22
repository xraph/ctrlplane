package api

import (
	"net/http"

	"github.com/xraph/forge"

	"github.com/xraph/ctrlplane/instance"
)

// toCreateInstanceRequest maps the HTTP DTO onto the service request.
func toCreateInstanceRequest(req *CreateInstanceRequest) instance.CreateRequest {
	out := instance.CreateRequest{
		Name:           req.Name,
		DatacenterID:   req.DatacenterID,
		ProviderName:   req.ProviderName,
		Region:         req.Region,
		Kind:           req.Kind,
		Services:       req.Services,
		Labels:         req.Labels,
		Variables:      req.Variables,
		VariableValues: req.VariableValues,
	}

	if req.Source != nil {
		out.Source = *req.Source
	}

	return out
}

// createInstance handles POST /v1/instances.
func (a *API) createInstance(ctx forge.Context, req *CreateInstanceRequest) (*instance.Instance, error) {
	inst, err := a.cp.Instances.Create(ctx.Context(), toCreateInstanceRequest(req))
	if err != nil {
		return nil, mapError(err)
	}

	_ = ctx.JSON(http.StatusCreated, inst)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// listInstances handles GET /v1/instances.
func (a *API) listInstances(ctx forge.Context, req *ListInstancesRequest) (*instance.ListResult, error) {
	limit := req.Limit
	if limit == 0 {
		limit = 20
	}

	opts := instance.ListOptions{
		State:    req.State,
		Label:    req.Label,
		Provider: req.Provider,
		Cursor:   req.Cursor,
		Limit:    limit,
	}

	result, err := a.cp.Instances.List(ctx.Context(), opts)
	if err != nil {
		return nil, mapError(err)
	}

	return result, nil
}

// getInstance handles GET /v1/instances/:instanceId.
func (a *API) getInstance(ctx forge.Context, req *GetInstanceRequest) (*instance.Instance, error) {
	inst, err := a.cp.Instances.Get(ctx.Context(), req.InstanceID)
	if err != nil {
		return nil, mapError(err)
	}

	return inst, nil
}

// toUpdateInstanceRequest maps the HTTP DTO onto the service request.
func toUpdateInstanceRequest(req *UpdateInstanceRequest) instance.UpdateRequest {
	return instance.UpdateRequest{
		Name:     req.Name,
		Services: req.Services,
		Labels:   req.Labels,
	}
}

// updateInstance handles PATCH /v1/instances/:instanceId.
func (a *API) updateInstance(ctx forge.Context, req *UpdateInstanceRequest) (*instance.Instance, error) {
	inst, err := a.cp.Instances.Update(ctx.Context(), req.InstanceID, toUpdateInstanceRequest(req))
	if err != nil {
		return nil, mapError(err)
	}

	return inst, nil
}

// deleteInstance handles DELETE /v1/instances/:instanceId.
func (a *API) deleteInstance(ctx forge.Context, req *DeleteInstanceRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Delete(ctx.Context(), req.InstanceID); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// startInstance handles POST /v1/instances/:instanceId/start.
func (a *API) startInstance(ctx forge.Context, req *InstanceActionRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Start(ctx.Context(), req.InstanceID); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// stopInstance handles POST /v1/instances/:instanceId/stop.
func (a *API) stopInstance(ctx forge.Context, req *InstanceActionRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Stop(ctx.Context(), req.InstanceID); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// restartInstance handles POST /v1/instances/:instanceId/restart.
func (a *API) restartInstance(ctx forge.Context, req *InstanceActionRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Restart(ctx.Context(), req.InstanceID); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// toScaleRequest maps the HTTP DTO onto the service request.
func toScaleRequest(req *ScaleInstanceRequest) instance.ScaleRequest {
	return instance.ScaleRequest{
		CPUMillis: req.CPUMillis,
		MemoryMB:  req.MemoryMB,
		Replicas:  req.Replicas,
	}
}

// scaleInstance handles POST /v1/instances/:instanceId/scale.
func (a *API) scaleInstance(ctx forge.Context, req *ScaleInstanceRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Scale(ctx.Context(), req.InstanceID, toScaleRequest(req)); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// suspendInstance handles POST /v1/instances/:instanceId/suspend.
func (a *API) suspendInstance(ctx forge.Context, req *SuspendInstanceRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Suspend(ctx.Context(), req.InstanceID, req.Reason); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}

// unsuspendInstance handles POST /v1/instances/:instanceId/unsuspend.
func (a *API) unsuspendInstance(ctx forge.Context, req *InstanceActionRequest) (*instance.Instance, error) {
	if err := a.cp.Instances.Unsuspend(ctx.Context(), req.InstanceID); err != nil {
		return nil, mapError(err)
	}

	_ = ctx.NoContent(http.StatusNoContent)

	//nolint:nilnil // response already written via ctx.JSON/ctx.NoContent.
	return nil, nil
}
