package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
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
	opts := []protocore.DataOpt{WithState(req.State)}
	imported, getDiags := req.Private.GetKey(ctx, importedKey)
	diags.Append(getDiags...)
	if len(imported) > 0 {
		opts = append(opts, protocore.WithImported())
	}

	ctx, d, err := a.begin(withPrivate(ctx, rsp.Private), diags, opts...)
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
	if len(imported) > 0 {
		diags.Append(rsp.Private.SetKey(ctx, importedKey, nil)...)
	}
}
