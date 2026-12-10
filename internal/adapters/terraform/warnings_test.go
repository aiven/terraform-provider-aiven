package terraform

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/stretchr/testify/require"
)

func TestWithWarnings(t *testing.T) {
	t.Parallel()

	t.Run("no collector is a no-op", func(t *testing.T) {
		require.NotPanics(t, func() { AddWarning(t.Context(), "summary", "detail") })
	})

	t.Run("appends warnings to the target", func(t *testing.T) {
		var target diag.Diagnostics

		ctx := WithWarnings(t.Context(), &target)
		AddWarning(ctx, "summary", "detail")
		AddAttributeWarning(ctx, path.Root("name"), "attr summary", "attr detail")
		AddWarnings(ctx, diag.NewWarningDiagnostic("raw summary", "detail"), diag.NewErrorDiagnostic("error", "detail"))

		require.Equal(t, 3, target.WarningsCount())
		require.True(t, target.Contains(diag.NewWarningDiagnostic("summary", "detail")))
		require.True(t, target.Contains(diag.NewAttributeWarningDiagnostic(
			path.Root("name"),
			"attr summary",
			"attr detail",
		)))
		require.True(t, target.Contains(diag.NewWarningDiagnostic("raw summary", "detail")))
	})
}
