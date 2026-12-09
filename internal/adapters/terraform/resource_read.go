package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func (a *resourceAdapter) Read(
	ctx context.Context,
	req resource.ReadRequest,
	rsp *resource.ReadResponse,
) {
	defer func() {
		state := rsp.State
		if rsp.State.Raw.IsNull() {
			// Framework still validates identity when Read removes a missing object.
			state = req.State
		}
		a.setIdentity(ctx, state, rsp.Identity, &rsp.Diagnostics)
	}()

	diags := &rsp.Diagnostics
	ctx, d, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		WithState(req.State),
	)
	if err != nil {
		diags.AddError("failed to read resource", err.Error())
		return
	}

	gone, err := a.hub.Read(ctx, a.resource.Resource, d)
	if gone {
		// Ignores all the other diagnostics: Terraform plans to create it again.
		rsp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		diags.AddError("failed to read resource", err.Error())
		return
	}
	rsp.State.Raw = tfValue(d)
}
