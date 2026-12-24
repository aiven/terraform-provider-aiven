package byocawsprovision

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/byoc"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	Resource.CheckConflict = checkProvision
}

// Check that the environment can be provisioned before sending a request.
// A previous attempt may already be running with a different IAM role.
func checkProvision(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	org := d.Get("organization_id").(string)
	id := d.Get("custom_cloud_environment_id").(string)
	env, err := client.CustomCloudEnvironmentGet(ctx, org, id)
	if err != nil {
		return fmt.Errorf("cannot verify the target environment %s/%s before provisioning: %w", org, id, err)
	}
	switch env.State {
	case byoc.CustomCloudEnvironmentStateTypeDraft, byoc.CustomCloudEnvironmentStateTypeCreationFailed:
		return nil
	case byoc.CustomCloudEnvironmentStateTypeActive:
		return fmt.Errorf("environment %s/%s is already active. Verify the original IAM role and import the provision resource if you intend to manage it", org, id)
	default:
		return fmt.Errorf("cannot provision environment %s/%s in state %q. Check its status and keep the original IAM role in place", org, id, env.State)
	}
}

func modifyPlan(ctx context.Context, client avngen.Client, d protocore.PlanData) error {
	// Terraform replans a replacement with an empty state and the first plan's private data.
	// Keep the ID even when no field changed, e.g. for replace_triggered_by.
	const priorIDKey = "prior_provision_id"
	if id, ok := d.GetStateOk("id"); ok {
		encoded, err := json.Marshal(id)
		if err != nil {
			return err
		}
		return protocore.SetPrivate(ctx, priorIDKey, encoded)
	}

	prior, err := protocore.GetPrivate(ctx, priorIDKey)
	if err != nil {
		return err
	}
	unknown := d.IsUnknown("custom_cloud_environment_id") || d.IsUnknown("organization_id")
	if len(prior) == 0 {
		// After a timeout the first provision may still have succeeded.
		// Catch retries before Terraform can destroy the role it depends on.
		if unknown {
			return nil
		}
		return checkProvision(ctx, client, d)
	}
	var id string
	if err := json.Unmarshal(prior, &id); err != nil {
		return fmt.Errorf("read prior provision ID: %w", err)
	}
	_, uuid, ok := strings.Cut(id, "/")
	if !ok {
		return fmt.Errorf("invalid prior provision ID %q", id)
	}
	// Require a different environment ID even if the organization changed.
	if !d.IsUnknown("custom_cloud_environment_id") && strings.EqualFold(uuid, d.Get("custom_cloud_environment_id").(string)) {
		return fmt.Errorf("cannot replace the provision resource for the same environment %q: deleting the old instance would delete the cloud", id)
	}
	if unknown {
		return fmt.Errorf("cannot verify that the replacement provisions a different environment from %q. "+
			"Resolve the new environment ID and organization in a separate apply before replacing the provision resource", id)
	}
	if err := checkProvision(ctx, client, d); err != nil {
		return err
	}
	return protocore.SetPrivate(ctx, priorIDKey, nil)
}
