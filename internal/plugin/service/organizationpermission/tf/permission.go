package tf

import (
	"context"

	"github.com/aiven/go-client-codegen/handler/accountteam"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/service/organizationpermission"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil/userconfig"
)

func NewResource() resource.Resource {
	return terraform.NewResource(terraform.ResourceOptions{
		Resource: organizationpermission.Resource,
		Schema:   patchedSchema,
	})
}

// patchedSchema adds "permissions" enum values that are not yet in OpenAPI spec.
// They are exactly the same as for teams.
func patchedSchema(ctx context.Context) schema.Schema {
	s := resourceSchema(ctx)
	b := s.Blocks["permissions"].(schema.SetNestedBlock)
	v := b.NestedObject.Attributes["permissions"].(schema.SetAttribute)
	v.MarkdownDescription = userconfig.
		Desc(v.MarkdownDescription).
		PossibleValuesString(accountteam.TeamTypeChoices()...).Build()
	b.NestedObject.Attributes["permissions"] = v
	return s
}
