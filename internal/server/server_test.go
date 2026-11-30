package server

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
)

// TestProviderSchemas builds every resource and data source, which runs the option checks
// that NewResource and NewDataSource otherwise run only when Terraform starts the provider.
// It lives outside internal/plugin: CI runs a package with its subpackages.
func TestProviderSchemas(t *testing.T) {
	t.Parallel()

	for name, newResource := range plugin.ResourcesMap() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rsp := new(resource.SchemaResponse)
			newResource().Schema(t.Context(), resource.SchemaRequest{}, rsp)
			require.False(t, rsp.Diagnostics.HasError(), "%v", rsp.Diagnostics)
		})
	}

	for name, newDataSource := range plugin.DataSourcesMap() {
		t.Run("datasource_"+name, func(t *testing.T) {
			t.Parallel()

			rsp := new(datasource.SchemaResponse)
			newDataSource().Schema(t.Context(), datasource.SchemaRequest{}, rsp)
			require.False(t, rsp.Diagnostics.HasError(), "%v", rsp.Diagnostics)
		})
	}
}
