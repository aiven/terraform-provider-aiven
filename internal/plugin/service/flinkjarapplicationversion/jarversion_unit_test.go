package flinkjarapplicationversion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestModifyPlanUnknownSource(t *testing.T) {
	t.Parallel()

	t.Run("new resource does not require replacement", func(t *testing.T) {
		d, err := protocore.NewData(
			resourceSchemaInternal(),
			ResourceOptions.IdentityFields,
			protocore.WithPlan(map[string]any{
				"source": protocore.Unknown,
			}),
		)
		require.NoError(t, err)

		require.NoError(t, modifyPlan(t.Context(), nil, d))
		require.Empty(t, d.RequiresReplaceKeys())
	})

	t.Run("existing resource requires replacement", func(t *testing.T) {
		d, err := protocore.NewData(
			resourceSchemaInternal(),
			ResourceOptions.IdentityFields,
			protocore.WithPlan(map[string]any{
				"source": protocore.Unknown,
			}),
			protocore.WithState(map[string]any{
				"id":            "project/service/application/version",
				fileSha256Field: "old-checksum",
			}),
		)
		require.NoError(t, err)

		require.NoError(t, modifyPlan(t.Context(), nil, d))
		require.Equal(t, []string{"source", fileSha256Field}, d.RequiresReplaceKeys())
	})
}
