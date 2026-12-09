package protocore

import (
	"context"
	"sync"
)

type Warning struct {
	Summary, Detail string
}

type warningCollector struct {
	mu  sync.Mutex
	add func(Warning)
}

type warningCollectorKey struct{}

// WithWarnings returns ctx with a request-scoped collector that passes each warning to add.
//
//	ctx = protocore.WithWarnings(ctx, func(w protocore.Warning) { diags.AddWarning(w.Summary, w.Detail) })
func WithWarnings(ctx context.Context, add func(Warning)) context.Context {
	return context.WithValue(ctx, warningCollectorKey{}, &warningCollector{add: add})
}

// AddWarning passes a warning to the collector in ctx, or drops it when there is none.
func AddWarning(ctx context.Context, summary, detail string) {
	addWarnings(ctx, Warning{Summary: summary, Detail: detail})
}

func addWarnings(ctx context.Context, warnings ...Warning) {
	c, ok := ctx.Value(warningCollectorKey{}).(*warningCollector)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, w := range warnings {
		c.add(w)
	}
}
