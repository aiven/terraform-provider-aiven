package flinkapplicationdeployment

import (
	"context"
	"errors"
	"strings"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	ResourceOptions.Delete = deleteView
}

// readModifier extracts deployment_id from the composite ID if it's not set,
// which happens during migration from the SDK provider that didn't store deployment_id as a separate attribute.
func readModifier(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
	if d.Get("deployment_id").(string) == "" && d.ID() != "" {
		parts := strings.SplitN(d.ID(), "/", 4)
		if len(parts) == 4 {
			return d.Set("deployment_id", parts[3])
		}
	}
	return nil
}

var errCanceled = errors.New("cancel requested, waiting for the deployment to stop")

// deleteView is one attempt of DeleteState, which re-issues it while it fails, until Read gets a 404.
// A running deployment must be canceled before it can be deleted, see
// https://api.aiven.io/doc/#tag/Service:_Flink/operation/ServiceFlinkDeleteApplicationDeployment
// A failed cancel means there's nothing to cancel.
func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	applicationID := d.Get("application_id").(string)
	deploymentID := d.Get("deployment_id").(string)
	if _, err := client.ServiceFlinkCancelApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID); err == nil {
		return errCanceled
	}
	_, err := client.ServiceFlinkDeleteApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID)
	return err
}
