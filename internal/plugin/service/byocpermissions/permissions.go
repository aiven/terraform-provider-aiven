package byocpermissions

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/byoc"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	Resource.Read = readPermissions
	Resource.Delete = deletePermissions
}

func readPermissions(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if !d.HasPlan() {
		return readView(ctx, client, d)
	}

	// After a successful write keep the resource managed even if the read fails.
	// Losing the ID would leave Terraform unable to revoke these grants on destroy.
	if err := protocore.SetIDFromFields(d, Resource.IdentityFields, Resource.IdentityFieldsOptional); err != nil {
		return err
	}
	got, err := client.CustomCloudEnvironmentPermissionsGet(ctx, d.Get("organization_id").(string), d.Get("custom_cloud_environment_id").(string))
	const detail = "Terraform saved the requested accounts and projects. Run terraform plan to verify the current permissions before relying on them."
	if err != nil {
		protocore.AddWarning(ctx, "Could not confirm BYOC permissions", detail)
	} else if !lo.ElementsMatch(d.Get("accounts").([]any), lo.ToAnySlice(got.Accounts)) ||
		!lo.ElementsMatch(d.Get("projects").([]any), lo.ToAnySlice(got.Projects)) {
		protocore.AddWarning(ctx, "BYOC permissions differ from the request", detail)
	}
	return nil
}

func deletePermissions(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return client.CustomCloudEnvironmentPermissionsSet(
		ctx,
		d.Get("organization_id").(string),
		d.Get("custom_cloud_environment_id").(string),
		&byoc.CustomCloudEnvironmentPermissionsSetIn{
			Accounts: []string{},
			Projects: []string{},
		},
	)
}
