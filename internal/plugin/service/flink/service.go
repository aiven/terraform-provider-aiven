package flink

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/util/serviceutil"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type operation = func(context.Context, avngen.Client, protocore.ResourceData) error

var svc = serviceutil.Service{Type: "flink"}

var (
	expandModifier  = svc.ExpandModifier
	flattenModifier = svc.FlattenModifier
	modifyPlan      = svc.ModifyPlan
)

func init() {
	svc.Wrap(Resource, DataSource)
	Resource.Delete = refuseRunningDeployments(Resource.Delete)
}

// refuseRunningDeployments refuses to delete the service while an application has a deployment that isn't "CANCELED".
func refuseRunningDeployments(del operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		project, name := d.Get("project").(string), d.Get("service_name").(string)
		apps, err := client.ServiceFlinkListApplications(ctx, project, name)
		if err != nil && !avngen.IsNotFound(err) {
			return fmt.Errorf("error listing Flink service applications: %w", err)
		}

		for _, app := range apps {
			deployments, err := client.ServiceFlinkListApplicationDeployments(ctx, project, name, app.Id)
			if err != nil && !avngen.IsNotFound(err) {
				return fmt.Errorf("error listing Flink service deployments: %w", err)
			}

			for _, v := range deployments {
				if v.Status != "CANCELED" {
					return fmt.Errorf(
						"cannot delete Flink service while there are running deployments: %s in state: %s; "+
							"please delete the deployment first and try again", v.Id, v.Status)
				}
			}
		}
		return del(ctx, client, d)
	}
}
