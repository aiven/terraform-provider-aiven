package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func (a *resourceAdapter) Create(
	ctx context.Context,
	req resource.CreateRequest,
	rsp *resource.CreateResponse,
) {
	defer func() { a.setIdentity(ctx, rsp.State, rsp.Identity, &rsp.Diagnostics) }()

	diags := &rsp.Diagnostics
	ctx, d, cancel, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		timeoutCreate,
		WithPlan(req.Plan),
		WithConfig(req.Config),
	)
	if err != nil {
		diags.AddError("failed to create resource", err.Error())
		return
	}
	defer cancel()

	if err := a.checkServiceReady(ctx, d); err != nil {
		diags.AddError("failed to create resource", err.Error())
		return
	}

	mode := a.resource.AlreadyExists
	if mode == AlreadyExistsConflict {
		if err := claimConflict(ctx, a.client, a.resource.TypeName, a.resource.Conflict, d); err != nil {
			diags.AddError("failed to create resource", err.Error())
			return
		}
	}

	// Terraform saves the state returned with an error as tainted, which keeps a created resource
	// manageable. Adopting and upserting resources save none, so the next apply runs Create again.
	keep := mode != AlreadyExistsAdopt && mode != AlreadyExistsUpsert
	err = a.resource.Create(ctx, a.client, d)
	switch {
	case mode == AlreadyExistsAdopt && protocore.IsConflict(err):
		// Adopted.
	case mode == AlreadyExistsConflict && protocore.IsAlreadyExists(err):
		// Created by the client's retry of a Create the API applied, or by someone else after the
		// listing. A tainted state would be replaced, deleting it, so a failed refresh saves none.
		keep = false
	case err != nil:
		// A failed Create call made the resource only if the create response set the ID.
		// The tainted resource keeps its conflict keys.
		if keep && d.ID() != "" {
			rsp.State.Raw = tfValue(d)
		} else if mode == AlreadyExistsConflict {
			releaseConflict(a.resource.TypeName, a.resource.Conflict, d)
		}
		diags.AddError("failed to create resource", err.Error())
		return
	}

	if a.resource.RefreshState != nil {
		// Checkpoint before the refresh: a failed Read may leave partial data in d.
		checkpointed := keep && a.ensurePostCreateID(d)
		if checkpointed {
			rsp.State.Raw = tfValue(d)
		}
		if err := a.refreshState(ctx, d); err != nil {
			// A Read may set a server-assigned ID the checkpoint didn't have.
			if keep && !checkpointed && a.ensurePostCreateID(d) {
				rsp.State.Raw = tfValue(d)
			}
			diags.AddError("failed to refresh state", err.Error())
			return
		}
	}

	rsp.State.Raw = tfValue(d)
}

// ensurePostCreateID reports whether d has a complete ID that is safe to checkpoint. Generated
// Create operations without a response rely on the subsequent Read to set the ID, even when every
// component is already known from configuration. Build that ID here so a refresh failure does not
// lose an otherwise successful Create.
func (a *resourceAdapter) ensurePostCreateID(d protocore.ResourceData) bool {
	return d.ID() != "" || (protocore.SetIDFromFields(d, a.resource.IdentityFields, a.resource.IdentityFieldsOptional) == nil && d.ID() != "")
}
