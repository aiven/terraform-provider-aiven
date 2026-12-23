package organizationpermission

import (
	"context"
	"fmt"
	"log"
	"sync"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/accountteam"
	"github.com/aiven/go-client-codegen/handler/organization"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil/userconfig"
)

// permissionLock locks Upsert operation to run conflict validation.
var permissionLock sync.Mutex

// envPermissionValidateConflict by default is true.
const (
	envPermissionValidateConflict = "AIVEN_ORGANIZATION_PERMISSION_VALIDATE_CONFLICT"
	permissionRegistryDocsURL     = "https://registry.terraform.io/providers/aiven/aiven/latest/docs/resources/organization_permission"
)

var Resource = &protocore.Resource{
	TypeName:       typeName,
	IdentityFields: []string{"organization_id", "resource_type", "resource_id"},
	Schema:         patchedSchema(),
	// Upsert saves no state when the read after Create fails: replacing a tainted resource revokes all direct grants.
	AlreadyExists: protocore.AlreadyExistsUpsert,
	Read:          readPermission,
	Create:        createPermission,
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

func createPermission(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	permissionLock.Lock()
	defer permissionLock.Unlock()
	err := validateConflict(ctx, client, d)
	if err != nil {
		return err
	}

	return updatePermission(ctx, client, d)
}

func updatePermission(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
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
	return d.Flatten(&map[string]any{"permissions": rsp})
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
