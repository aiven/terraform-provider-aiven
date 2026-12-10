package terraform

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestWithWarnings(t *testing.T) {
	t.Parallel()

	t.Run("no collector is a no-op", func(t *testing.T) {
		require.NotPanics(t, func() { protocore.AddWarning(t.Context(), "summary", "detail") })
	})

	t.Run("appends warnings to the target", func(t *testing.T) {
		var target diag.Diagnostics

		ctx := WithWarnings(t.Context(), &target)
		protocore.AddWarning(ctx, "summary", "detail")

		require.Equal(t, diag.Diagnostics{diag.NewWarningDiagnostic("summary", "detail")}, target)
	})
}
