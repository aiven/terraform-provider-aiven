package tf

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/service/organization"
)

func NewResource() resource.Resource {
	return terraform.NewResource(terraform.ResourceOptions{
		Resource: organization.Resource,
		Schema:   resourceSchema,
	})
}

func NewDataSource() datasource.DataSource {
	return terraform.NewDataSource(terraform.DataSourceOptions{
		Resource:         organization.DataSource,
		Schema:           datasourceSchema,
		ConfigValidators: datasourceConfigValidators,
	})
}

func datasourceConfigValidators(ctx context.Context, client avngen.Client) []datasource.ConfigValidator {
	validatable := path.Expressions{
		path.MatchRoot("id"),
		path.MatchRoot("name"),
	}

	return []datasource.ConfigValidator{
		datasourcevalidator.Conflicting(validatable...),
		datasourcevalidator.AtLeastOneOf(validatable...),
	}
}
