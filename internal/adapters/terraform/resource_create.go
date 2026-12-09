package terraform

import (
	"context"
	"errors"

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
	ctx, d, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		WithPlan(req.Plan),
		WithConfig(req.Config),
	)
	if err != nil {
		diags.AddError("failed to create resource", err.Error())
		return
	}

	// Terraform saves the state returned with an error as tainted, which keeps a created resource manageable.
	err = a.hub.Create(ctx, a.resource.Resource, d, func() { rsp.State.Raw = tfValue(d) })
	if err != nil {
		diags.AddError(failedSummary("failed to create resource", err), err.Error())
		return
	}
	rsp.State.Raw = tfValue(d)
}

// failedSummary is the diagnostic summary for err, with the one of a failed refresh.
func failedSummary(summary string, err error) string {
	var e *protocore.Error
	if errors.As(err, &e) && e.Kind == protocore.KindRefreshFailed {
		return "failed to refresh state"
	}
	return summary
}
