package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// WithWarnings returns ctx with a request-scoped collector that appends warnings to target.
// Goroutines that add warnings must finish before target is read.
func WithWarnings(ctx context.Context, target *diag.Diagnostics) context.Context {
	return protocore.WithWarnings(ctx, func(w protocore.Warning) { target.AddWarning(w.Summary, w.Detail) })
}
