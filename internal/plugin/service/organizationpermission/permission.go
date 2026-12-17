package organizationpermission

import (
	"context"
	"fmt"
	"log"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/accountteam"
	"github.com/aiven/go-client-codegen/handler/organization"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil/userconfig"
)

// envPermissionValidateConflict by default is true.
const (
	envPermissionValidateConflict = "AIVEN_ORGANIZATION_PERMISSION_VALIDATE_CONFLICT"
	permissionRegistryDocsURL     = "https://registry.terraform.io/providers/aiven/aiven/latest/docs/resources/organization_permission"
)

var Resource = &protocore.Resource{
	TypeName:       typeName,
	IdentityFields: []string{"organization_id", "resource_type", "resource_id"},
	Schema:         patchedSchema(),
	Read:           readPermission,
	// A failed refresh must not taint the entire permissions collection.
	// Replacing it would revoke all direct grants before attempting the PUT.
	AlreadyExists: protocore.AlreadyExistsUpsert,
	CheckConflict: validateConflict,
	ModifyPlan:    modifyPlan,
	Create:        updatePermission,
	Update:        updatePermission,
	Delete:        deletePermission,
}

// patchedSchema adds "permissions" enum values that are not yet in OpenAPI spec.
// They are exactly the same as for teams.
func patchedSchema() *protocore.Schema {
	s := resourceSchemaInternal()
	v := s.Properties["permissions"].Items.Properties["permissions"]
	v.Description = userconfig.
		Desc(v.Description).
		PossibleValuesString(accountteam.TeamTypeChoices()...).BuildNeutral()
	return s
}

func modifyPlan(_ context.Context, _ avngen.Client, d protocore.PlanData) error {
	return validatePrincipals(d)
}

// There is no ordering between permission blocks in a Terraform set.
// Reject conflicting blocks before replacing any grants.
func validatePrincipals(d protocore.ResourceData) error {
	type principal struct{ kind, id string }
	seen := make(map[principal]bool)
	for _, item := range d.Get("permissions").([]any) {
		block, _ := item.(map[string]any)
		key := principal{}
		key.kind, _ = block["principal_type"].(string)
		key.id, _ = block["principal_id"].(string)
		if key.id == "" || key.kind == "" {
			continue // Computed at apply. Check again before the PUT.
		}
		if seen[key] {
			return fmt.Errorf("use one permissions block for %s %q and specify all its permissions together", key.kind, key.id)
		}
		seen[key] = true
	}
	return nil
}

func updatePermission(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if err := validatePrincipals(d); err != nil {
		return err
	}

	var req organization.PermissionsSetIn
	err := d.Expand(&req)
	if err != nil {
		return err
	}

	orgID := d.Get("organization_id").(string)
	resourceType := d.Get("resource_type").(string)
	resourceID := d.Get("resource_id").(string)
	err = client.PermissionsSet(ctx, orgID, organization.ResourceType(resourceType), resourceID, &req)
	if err != nil {
		return err
	}

	return d.SetID(orgID, resourceType, resourceID)
}

func readPermission(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	rsp, err := client.PermissionsGet(
		ctx,
		d.Get("organization_id").(string),
		organization.ResourceType(d.Get("resource_type").(string)),
		d.Get("resource_id").(string),
	)
	if err != nil {
		return err
	}
	// Confirm the entire set before Flatten overwrites the plan. An ordinary
	// refresh must still report changes made outside Terraform.
	if d.HasPlan() {
		var want []organization.PermissionIn
		if err := protocore.Remarshal(d.Get("permissions"), &want); err != nil {
			return err
		}
		if !permissionsMatch(want, rsp) {
			return fmt.Errorf("%w: waiting for the requested permissions", protocore.ErrRefreshStateDesired)
		}
	}
	return d.Flatten(&map[string]any{"permissions": rsp})
}

// Both the permission blocks and the roles within each block are sets.
func permissionsMatch(want []organization.PermissionIn, got []organization.PermissionOut) bool {
	return len(want) == len(got) && lo.EveryBy(want, func(w organization.PermissionIn) bool {
		return lo.ContainsBy(got, func(g organization.PermissionOut) bool {
			return w.PrincipalId == g.PrincipalId && w.PrincipalType == g.PrincipalType &&
				lo.ElementsMatch(w.Permissions, g.Permissions)
		})
	})
}

func deletePermission(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	orgID := d.Get("organization_id").(string)
	resourceType := d.Get("resource_type").(string)
	resourceID := d.Get("resource_id").(string)
	return client.PermissionsSet(ctx, orgID, organization.ResourceType(resourceType), resourceID, &organization.PermissionsSetIn{
		Permissions: make([]organization.PermissionIn, 0),
	})
}

func validateConflict(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	orgID := d.Get("organization_id").(string)
	resourceType := d.Get("resource_type").(string)
	resourceID := d.Get("resource_id").(string)
	v, err := client.PermissionsGet(ctx, orgID, organization.ResourceType(resourceType), resourceID)
	if err != nil {
		return err
	}

	fullID := fmt.Sprintf("%s/%s/%s", orgID, resourceType, resourceID)

	switch {
	case len(v) == 0:
		// The remote state is empty.
		// Can proceed with the upsert.
	case util.EnvBool(envPermissionValidateConflict, true):
		// The remote state is not empty and the validation is enabled.
		return fmt.Errorf(
			"resource conflict: The target %q already has permissions configured. "+
				"This likely indicates another `aiven_organization_permission` resource is managing these permissions "+
				"Please follow the [instructions](%s)",
			fullID,
			permissionRegistryDocsURL,
		)
	default:
		log.Printf(
			"[WARNING] Conflict validation is disabled. "+
				"The remote state is not empty and will be overridden. "+
				"This will cause issues if %q is managed by another resource.",
			fullID,
		)
	}
	return nil
}
