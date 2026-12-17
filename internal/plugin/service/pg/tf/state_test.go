package tf

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestPGSDKStateDecoding(t *testing.T) {
	// terraform show -json decodes the saved state with the current schema
	// before the provider has had a chance to refresh or upgrade it. SDKv2
	// wrote the empty list even when the option was never configured.
	ctx := t.Context()
	rs := resourceSchema(ctx)
	for name, typ := range map[string]tftypes.Type{
		"resource":    rs.Type().TerraformType(ctx),
		"data source": datasourceSchema(ctx).Type().TerraformType(ctx),
	} {
		t.Run(name, func(t *testing.T) {
			for _, raw := range []string{
				`{"pg_user_config":[{"pg_qualstats":[]}]}`,
				`{"pg_user_config":[{"pg_qualstats":[{
					"enabled":true, "min_err_estimate_num":1, "min_err_estimate_ratio":2,
					"track_constants":false, "track_pg_catalog":true
				}]}]}`,
			} {
				_, err := tftypes.ValueFromJSON([]byte(raw), typ)
				require.NoError(t, err)
			}
		})
	}

	// Compatibility with stored values must not bring back configuration
	// of an option no longer accepted by the service.
	config := rs.Blocks["pg_user_config"].(schema.ListNestedBlock).NestedObject
	require.NotContains(t, config.Blocks, "pg_qualstats")
	field, ok := config.Attributes["pg_qualstats"]
	require.True(t, ok)
	require.True(t, field.IsComputed())
	require.False(t, field.IsOptional())
}
