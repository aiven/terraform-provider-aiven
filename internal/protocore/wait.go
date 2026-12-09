package protocore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// defaultRetryDelay is the delay between the refresh and the delete poller attempts.
const defaultRetryDelay = 5 * time.Second

// refreshState reads the resource after Create or Update until it matches Resource.RefreshState and RefreshStateCheck,
// or ctx (the create/update timeout) ends.
func (g *lifecycle) refreshState(ctx context.Context, d ResourceData) error {
	opts := cmp.Or(g.r.RefreshState, &RefreshStateOptions{})
	if opts.Delay != 0 {
		delay := time.NewTimer(opts.Delay)
		defer delay.Stop()
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-delay.C:
		}
	}

	return poll(ctx, cmp.Or(opts.RetryDelay, defaultRetryDelay), func(ctx context.Context) (pollResult, error) {
		err := g.r.Read(ctx, g.client, d)
		switch {
		case isRefreshStateRetryable(err):
			return pollRetry, err
		case err != nil:
			return pollFail, err
		}

		if len(opts.Desired) > 0 {
			value, ok := d.GetOk(opts.Attribute)
			if ok && slices.ContainsFunc(opts.Failed, func(failed string) bool { return Equal(value, failed) }) {
				return pollFail, fmt.Errorf("%w: %q is `%v`", ErrRefreshStateFailed, opts.Attribute, value)
			}
			if !ok || !slices.ContainsFunc(opts.Desired, func(desired string) bool { return Equal(value, desired) }) {
				return pollRetry, fmt.Errorf(
					"%w: expected %q to be one of `%v`, got `%v`",
					ErrRefreshStateDesired,
					opts.Attribute,
					opts.Desired,
					value,
				)
			}
		}

		if g.r.RefreshStateCheck == nil {
			return pollDone, nil
		}
		// Only ErrRefreshStateDesired polls again: any other error, e.g. a bug in RefreshStateCheck, fails at once
		// instead of spinning until the timeout.
		err = g.r.RefreshStateCheck(d)
		switch {
		case err == nil:
			return pollDone, nil
		case errors.Is(err, ErrRefreshStateDesired) && !errors.Is(err, ErrRefreshStateFailed):
			return pollRetry, err
		}
		return pollFail, err
	})
}

// isRefreshStateRetryable reports whether refreshState retries a Read error: the API may not list
// a new resource yet (404, ErrNotFound) or grant access to it (403, e.g., "organization_project"),
// or Read returned ErrRefreshStateDesired.
func isRefreshStateRetryable(err error) bool {
	return IsNotFound(err) || isForbidden(err) || errors.Is(err, ErrRefreshStateDesired)
}

// errDeleteStateDesired indicates the delete poller's terminal state was not yet reached after a Read.
var errDeleteStateDesired = errors.New("resource has not reached the desired deleted state")

// deleteState deletes the resource and polls until the API reports it gone (404), or Attribute
// matches any DeleteStateOptions.Desired value, or ctx (the delete timeout) ends.
//
// Delete is issued until it succeeds once, then each attempt only reads. While Delete errors
// (404 = already gone, 409 = dependents still detaching) it is re-issued and the Read decides:
// a 404 completes the delete, any other Read error fails it. A timeout reports the last Delete error.
// ErrDeleteStateFailed from Delete stops deletion before Read.
func (g *lifecycle) deleteState(ctx context.Context, d ResourceData) error {
	opts := g.r.DeleteState
	deleted := false
	return poll(ctx, cmp.Or(opts.RetryDelay, defaultRetryDelay), func(ctx context.Context) (pollResult, error) {
		var deleteErr error
		if !deleted {
			deleteErr = g.r.Delete(ctx, g.client, d)
			if errors.Is(deleteErr, ErrDeleteStateFailed) {
				return pollFail, deleteErr
			}
			deleted = deleteErr == nil
		}

		err := g.r.Read(ctx, g.client, d)
		switch {
		case IsNotFound(err):
			return pollDone, nil
		case err != nil:
			return pollFail, err
		}

		if len(opts.Desired) == 0 {
			return pollRetry, errors.Join(
				fmt.Errorf("%w: waiting for the resource to be gone", errDeleteStateDesired),
				deleteErr,
			)
		}
		if opts.deleted(d) {
			return pollDone, nil
		}
		return pollRetry, errors.Join(
			fmt.Errorf(
				"%w: expected %q to be one of `%v`, got `%v`",
				errDeleteStateDesired,
				opts.Attribute,
				opts.Desired,
				d.Get(opts.Attribute),
			),
			deleteErr,
		)
	})
}

// deleted reports whether the read d has a Desired state, for an API that keeps deleted resources.
func (o *DeleteStateOptions) deleted(d ResourceData) bool {
	if o == nil || len(o.Desired) == 0 {
		return false
	}
	value, ok := d.GetOk(o.Attribute)
	return ok && slices.ContainsFunc(o.Desired, func(desired string) bool { return Equal(value, desired) })
}
