package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func (a *resourceAdapter) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	rsp *resource.DeleteResponse,
) {
	diags := &rsp.Diagnostics
	ctx, d, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		WithState(req.State),
	)
	if err != nil {
		diags.AddError("failed to delete resource", err.Error())
		return
	}

	if err := a.hub.Delete(ctx, a.resource.Resource, d); err != nil {
		diags.AddError("failed to delete resource", err.Error())
	}
}
