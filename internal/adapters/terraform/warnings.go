package terraform

import (
	"context"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
)

type warningCollector struct {
	mu     sync.Mutex
	target *diag.Diagnostics
}

type warningCollectorKey struct{}

// WithWarnings returns ctx with a request-scoped collector that appends warnings to target.
// Goroutines that add warnings must finish before target is read.
func WithWarnings(ctx context.Context, target *diag.Diagnostics) context.Context {
	return context.WithValue(ctx, warningCollectorKey{}, &warningCollector{target: target})
}

// AddWarning appends a warning diagnostic to the request-scoped collector stored in ctx.
// If the context has no collector, the warning is ignored.
func AddWarning(ctx context.Context, summary, detail string) {
	AddWarnings(ctx, diag.NewWarningDiagnostic(summary, detail))
}

// AddAttributeWarning appends an attribute warning diagnostic to the request-scoped collector stored in ctx.
// If the context has no collector, the warning is ignored.
func AddAttributeWarning(ctx context.Context, attributePath path.Path, summary, detail string) {
	AddWarnings(ctx, diag.NewAttributeWarningDiagnostic(attributePath, summary, detail))
}

// AddWarnings appends diagnostic warnings to the request-scoped collector stored in ctx.
// If the context has no collector, the diagnostics are ignored.
func AddWarnings(ctx context.Context, in ...diag.Diagnostic) {
	collector, ok := ctx.Value(warningCollectorKey{}).(*warningCollector)
	if !ok || collector == nil {
		return
	}

	collector.mu.Lock()
	defer collector.mu.Unlock()

	collector.target.Append(diag.Diagnostics(in).Warnings()...)
}
