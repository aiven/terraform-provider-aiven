package terraform

import (
	"context"
	"fmt"
	"time"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// Design note. Each attempt returns its decision, done, retry or fail, with the error to report.
// The decision isn't derived from the error by a retry predicate, so sentinel errors don't steer the
// loop: they stay the contract between hooks and the adapter, which an attempt translates in place.

// pollResult is what a poll attempt found.
type pollResult int

const (
	pollDone pollResult = iota
	// pollRetry means not yet: poll again after the delay.
	pollRetry
	pollFail
)

// poll calls attempt every delay until it's done or fails, or ctx ends. On timeout, ctx's error
// wraps the last attempt's error, so the user sees why it didn't finish. Only the last attempt's
// warnings are kept.
func poll(ctx context.Context, delay time.Duration, attempt func(context.Context) (pollResult, error)) error {
	var last []protocore.Warning
	defer func() {
		for _, w := range last {
			protocore.AddWarning(ctx, w.Summary, w.Detail)
		}
	}()
	for {
		var warnings []protocore.Warning
		result, err := attempt(protocore.WithWarnings(ctx, func(w protocore.Warning) { warnings = append(warnings, w) }))
		last = warnings
		if result != pollRetry {
			return err
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			if err == nil {
				return context.Cause(ctx)
			}
			return fmt.Errorf("%w: %w", context.Cause(ctx), err)
		case <-timer.C:
		}
	}
}
