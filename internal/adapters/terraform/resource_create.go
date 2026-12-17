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
	saved := false
	err = a.hub.Create(ctx, a.resource.Resource, d, func() {
		rsp.State.Raw = tfValue(d)
		saved = true
	})
	if err != nil {
		detail := err.Error()
		// An upsert can take effect even if its confirmation failed. Destroy
		// cannot undo it when the hub deliberately skipped the checkpoint.
		var e *protocore.Error
		if !saved && errors.As(err, &e) && (e.Kind == protocore.KindRefreshFailed || e.ID != "") {
			detail += "\n\nTerraform did not save this resource in state. Check Aiven for changes before retrying or " +
				"destroying related resources. If the resource exists and supports import, verify its configuration and import it."
		}
		diags.AddError(failedSummary("failed to create resource", err), detail)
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
