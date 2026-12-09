package terraform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// defaultRefreshStateRetryDelay is the fixed delay between Read attempts when
// RefreshStateOptions.retryDelay is zero.
const defaultRefreshStateRetryDelay = time.Second * 5

// refreshState reads the resource after Create or Update until it matches ResourceOptions.RefreshState,
// or ctx (the create/update timeout) ends.
func (a *resourceAdapter) refreshState(ctx context.Context, rd protocore.ResourceData) error {
	opts := a.resource.RefreshState
	if opts.Delay != 0 {
		delay := time.NewTimer(opts.Delay)
		defer delay.Stop()
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-delay.C:
		}
	}

	retryDelay := cmp.Or(opts.retryDelay, defaultRefreshStateRetryDelay)
	return poll(ctx, retryDelay, func(ctx context.Context) (pollResult, error) {
		err := a.resource.Read(ctx, a.client, rd)
		switch {
		case isRefreshStateRetryable(err):
			return pollRetry, err
		case err != nil:
			return pollFail, err
		}

		if len(opts.Desired) > 0 {
			value, ok := rd.GetOk(opts.Attribute)
			if ok && slices.ContainsFunc(opts.Failed, func(failed string) bool { return protocore.Equal(value, failed) }) {
				return pollFail, fmt.Errorf("%w: %q is `%v`", protocore.ErrRefreshStateFailed, opts.Attribute, value)
			}
			if !ok || !slices.ContainsFunc(opts.Desired, func(desired string) bool { return protocore.Equal(value, desired) }) {
				return pollRetry, fmt.Errorf(
					"%w: expected %q to be one of `%v`, got `%v`",
					protocore.ErrRefreshStateDesired,
					opts.Attribute,
					opts.Desired,
					value,
				)
			}
		}

		if opts.Check == nil {
			return pollDone, nil
		}
		err = opts.Check(rd)
		switch {
		case err == nil:
			return pollDone, nil
		case errors.Is(err, protocore.ErrRefreshStateFailed):
			return pollFail, err
		case errors.Is(err, protocore.ErrRefreshStateDesired):
			return pollRetry, err
		}
		// Any other error means the backend hasn't converged yet.
		return pollRetry, fmt.Errorf("%w: %w", protocore.ErrRefreshStateDesired, err)
	})
}

// isRefreshStateRetryable reports whether refreshState retries a Read error: the API may not list
// a new resource yet (404, ErrNotFound) or grant access to it (403, e.g., "organization_project"),
// or Read returned ErrRefreshStateDesired.
func isRefreshStateRetryable(err error) bool {
	return protocore.IsNotFound(err) || protocore.IsForbidden(err) || errors.Is(err, protocore.ErrRefreshStateDesired)
}
