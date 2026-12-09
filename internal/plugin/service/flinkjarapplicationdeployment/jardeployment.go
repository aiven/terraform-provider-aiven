package flinkjarapplicationdeployment

import (
	"context"
	"errors"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	ResourceOptions.Create = createViewRestartEnabled
	ResourceOptions.Delete = deleteView
	ResourceOptions.Read = readViewRestartEnabled
}

// createViewRestartEnabled materializes the API default when the configuration omits restart_enabled.
// The schema carries no default so a refreshless migration plan can preserve the legacy null or
// an explicit false instead of forcing replacement. A new deployment has no value to preserve.
// todo: remove this create override in v5.0.0 together with dropDefault and useStateForUnknown,
// and let the schema apply the default.
func createViewRestartEnabled(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if _, ok := d.GetOk("restart_enabled"); !ok {
		if err := d.Set("restart_enabled", true); err != nil {
			return err
		}
	}

	return createView(ctx, client, d)
}

// readViewRestartEnabled fills restart_enabled, which the API accepts on create but never returns.
// SDKv2 left the attribute absent when the configuration omitted it, and an imported deployment
// has no value either. Existing state is left as it is: a stored value is the one the deployment
// was created with.
//
// An import can only assume the API default, so importing a deployment created with
// restart_enabled = false and declaring that value plans a replacement. Storing a null instead
// would plan one for either value, since the attribute forces replacement when it changes.
func readViewRestartEnabled(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	err := readView(ctx, client, d)
	if err != nil {
		return err
	}

	// A value stored by a previous apply is the one the deployment was created with.
	if _, ok := d.GetOk("restart_enabled"); ok {
		return nil
	}

	return d.Set("restart_enabled", true)
}

var errCanceled = errors.New("cancel requested, waiting for the deployment to stop")

// deleteView is one attempt of DeleteState, which re-issues it while it fails, until Read gets a 404.
// A running deployment must be canceled before it can be deleted, see
// https://api.aiven.io/doc/#tag/Service:_Flink/operation/ServiceFlinkGetJarApplicationDeployment
// A failed cancel means there's nothing to cancel.
func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	applicationID := d.Get("application_id").(string)
	deploymentID := d.Get("deployment_id").(string)
	if _, err := client.ServiceFlinkCancelJarApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID); err == nil {
		return errCanceled
	}
	_, err := client.ServiceFlinkDeleteJarApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID)
	return err
}
