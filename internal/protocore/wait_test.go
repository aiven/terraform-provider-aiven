package protocore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"
)

func TestRefreshState(t *testing.T) {
	// Use short retry delays so the poll delay stays in the microsecond range.
	const fastRetryDelay = time.Microsecond

	// fastRefreshLifecycle builds a *lifecycle wired for fast tests: short retry delay. Per-test config
	// (RefreshState, RefreshState.Delay, etc.) is layered on top of the returned lifecycle's
	// resource by the caller.
	fastRefreshLifecycle := func(read View) *lifecycle {
		return &lifecycle{
			r: &Resource{
				Read:         read,
				RefreshState: &RefreshStateOptions{RetryDelay: fastRetryDelay},
			},
		}
	}

	t.Run("keeps outer warnings and merges only last try warnings", func(t *testing.T) {
		var got []Warning

		outerCtx := WithWarnings(t.Context(), func(w Warning) { got = append(got, w) })
		AddWarning(outerCtx, "outer-1", "detail")
		AddWarning(outerCtx, "outer-2", "detail")

		warningsByTry := [][]Warning{
			{{Summary: "try-1-a", Detail: "detail"}, {Summary: "try-1-b", Detail: "detail"}},
			{{Summary: "try-2-a", Detail: "detail"}, {Summary: "try-2-b", Detail: "detail"}},
		}

		attempts := 0
		g := &lifecycle{
			r: &Resource{
				RefreshState: &RefreshStateOptions{RetryDelay: fastRetryDelay},
				Read: func(ctx context.Context, _ avngen.Client, _ ResourceData) error {
					attempts++
					addWarnings(ctx, warningsByTry[attempts-1]...)

					if attempts == 1 {
						return avngen.Error{Status: http.StatusNotFound, Message: "not ready"}
					}

					return nil
				},
			},
		}

		err := g.refreshState(outerCtx, nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
		require.Equal(t, []Warning{
			{Summary: "outer-1", Detail: "detail"},
			{Summary: "outer-2", Detail: "detail"},
			{Summary: "try-2-a", Detail: "detail"},
			{Summary: "try-2-b", Detail: "detail"},
		}, got)
	})

	t.Run("returns nil when read succeeds on the first try", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})

		err := g.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 1, attempts)
	})

	t.Run("does not retry on a non-retryable error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return boom
		})

		err := g.refreshState(t.Context(), nil)

		require.ErrorIs(t, err, boom)
		require.Equal(t, 1, attempts, "non-retryable errors must not trigger retries")
	})

	t.Run("retries on 404 then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			if attempts < 3 {
				return avngen.Error{Status: http.StatusNotFound, Message: "not ready"}
			}
			return nil
		})

		err := g.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 3, attempts)
	})

	t.Run("retries on wrapped ErrNotFound then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			if attempts == 1 {
				return fmt.Errorf("lookup: %w", ErrNotFound)
			}
			return nil
		})

		err := g.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
	})

	t.Run("retries on 403 then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			if attempts == 1 {
				return avngen.Error{Status: http.StatusForbidden, Message: "eventual consistency"}
			}
			return nil
		})

		err := g.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
	})

	t.Run("retries an unknown value until a desired value is reached", func(t *testing.T) {
		t.Parallel()

		// An unlisted backend state is pending rather than an implicit failure.
		rd := newFakeData(map[string]any{"state": "FUTURE_STATE"})

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, rd ResourceData) error {
			attempts++
			if attempts >= 2 {
				require.NoError(t, rd.Set("state", "ACTIVE"))
			}
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{RetryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE"}}

		err := g.refreshState(t.Context(), rd)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
		require.Equal(t, "ACTIVE", rd.Get("state"))
	})

	t.Run("accepts any desired value", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"state": "PENDING_PEER"})

		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{RetryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE", "PENDING_PEER"}}

		err := g.refreshState(t.Context(), rd)

		require.NoError(t, err)
	})

	t.Run("checks the configured attribute", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "ACTIVE"})

		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{RetryDelay: fastRetryDelay, Attribute: "status", Desired: []string{"ACTIVE"}}

		err := g.refreshState(t.Context(), rd)

		require.NoError(t, err)
	})

	t.Run("keeps a missing attribute pending even when desired contains its zero value", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{})

		ctx, cancel := context.WithCancel(t.Context())
		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			cancel()
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{RetryDelay: fastRetryDelay, Attribute: "state", Desired: []string{""}}

		err := g.refreshState(ctx, rd)

		require.ErrorIs(t, err, context.Canceled)
		require.GreaterOrEqual(t, attempts, 1)
	})

	t.Run("fails immediately on a configured failed value", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"state": "ERROR"})

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{
			RetryDelay: fastRetryDelay,
			Attribute:  "state",
			Desired:    []string{"ACTIVE"},
			Failed:     []string{"ERROR"},
		}

		err := g.refreshState(t.Context(), rd)

		require.ErrorIs(t, err, ErrRefreshStateFailed)
		require.Equal(t, 1, attempts)
		require.Contains(t, err.Error(), "\"state\" is `ERROR`")
	})

	t.Run("failed values take precedence over desired values", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"state": "ERROR"})

		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			return nil
		})
		g.r.RefreshState = &RefreshStateOptions{
			RetryDelay: fastRetryDelay,
			Attribute:  "state",
			Desired:    []string{"ACTIVE", "ERROR"},
			Failed:     []string{"ERROR"},
		}

		err := g.refreshState(t.Context(), rd)

		require.ErrorIs(t, err, ErrRefreshStateFailed)
		require.Contains(t, err.Error(), `"state"`)
	})

	t.Run("retries until the context deadline when the desired state is never reached", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"state": "PENDING"})

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil // Never transitions to ACTIVE, so the poll runs until ctx is cancelled.
		})
		g.r.RefreshState = &RefreshStateOptions{RetryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE"}}

		// The fixed retry delay is fastRetryDelay (1µs), so a 300ms window comfortably allows many
		// attempts before the deadline.
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err := g.refreshState(ctx, rd)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Greater(t, attempts, 1, "must keep polling until the deadline rather than giving up early")
	})

	t.Run("stops when RefreshState.Check returns a non-desired error", func(t *testing.T) {
		t.Parallel()

		checkErr := errors.New("not converged")
		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})
		g.r.RefreshState.Check = func(_ ResourceData) error {
			return checkErr
		}

		// A retry regression fails fast on the deadline instead of hanging the test.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		err := g.refreshState(ctx, nil)

		require.ErrorIs(t, err, checkErr)
		require.NotErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, 1, attempts)
	})

	t.Run("stops when RefreshState.Check reports a failed state", func(t *testing.T) {
		t.Parallel()

		unexpectedRetry := errors.New("unexpected retry")
		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			if attempts > 1 {
				return unexpectedRetry
			}
			return nil
		})
		g.r.RefreshState.Check = func(_ ResourceData) error {
			return fmt.Errorf("custom check: %w", ErrRefreshStateFailed)
		}

		err := g.refreshState(t.Context(), nil)

		require.ErrorIs(t, err, ErrRefreshStateFailed)
		require.NotErrorIs(t, err, ErrRefreshStateDesired)
		require.NotErrorIs(t, err, unexpectedRetry)
		require.Equal(t, 1, attempts)
	})

	t.Run("polls while RefreshState.Check returns ErrRefreshStateDesired", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})
		g.r.RefreshState.Check = func(_ ResourceData) error {
			if attempts < 3 {
				return fmt.Errorf("%w: password is not available yet", ErrRefreshStateDesired)
			}
			return nil
		}

		require.NoError(t, g.refreshState(t.Context(), nil))
		require.Equal(t, 3, attempts)
	})

	t.Run("returns ctx error when RefreshState.Delay is interrupted by ctx cancellation", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})
		g.r.RefreshState.Delay = time.Hour

		err := g.refreshState(ctx, nil)

		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, 0, attempts, "read must not be called when ctx is cancelled during RefreshState.Delay")
	})

	t.Run("applies RefreshState.Delay before the first attempt", func(t *testing.T) {
		t.Parallel()

		const refreshStateDelay = 25 * time.Millisecond

		attempts := 0
		g := fastRefreshLifecycle(func(_ context.Context, _ avngen.Client, _ ResourceData) error {
			attempts++
			return nil
		})
		g.r.RefreshState.Delay = refreshStateDelay

		start := time.Now()
		err := g.refreshState(t.Context(), nil)
		elapsed := time.Since(start)

		require.NoError(t, err)
		require.Equal(t, 1, attempts)
		require.GreaterOrEqual(t, elapsed, refreshStateDelay)
	})
}

func TestIsRefreshStateRetryable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil error", err: nil, want: false},
		{name: "ErrNotFound sentinel", err: ErrNotFound, want: true},
		{name: "wrapped ErrNotFound", err: fmt.Errorf("lookup: %w", ErrNotFound), want: true},
		{name: "avngen 404", err: avngen.Error{Status: http.StatusNotFound}, want: true},
		{name: "wrapped avngen 404", err: fmt.Errorf("api: %w", avngen.Error{Status: http.StatusNotFound}), want: true},
		{name: "avngen 403", err: avngen.Error{Status: http.StatusForbidden}, want: true},
		{name: "wrapped avngen 403", err: fmt.Errorf("api: %w", avngen.Error{Status: http.StatusForbidden}), want: true},
		{name: "ErrRefreshStateDesired sentinel", err: ErrRefreshStateDesired, want: true},
		{name: "wrapped ErrRefreshStateDesired", err: fmt.Errorf("mismatch: %w", ErrRefreshStateDesired), want: true},
		{name: "ErrRefreshStateFailed sentinel", err: ErrRefreshStateFailed, want: false},
		{name: "wrapped ErrRefreshStateFailed", err: fmt.Errorf("failed: %w", ErrRefreshStateFailed), want: false},
		{name: "avngen 500", err: avngen.Error{Status: http.StatusInternalServerError}, want: false},
		{name: "avngen 400", err: avngen.Error{Status: http.StatusBadRequest}, want: false},
		{name: "unrelated error", err: errors.New("boom"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, isRefreshStateRetryable(tt.err))
		})
	}
}

func TestDeleteState(t *testing.T) {
	const fastRetryDelay = time.Microsecond

	// fastDeleteLifecycle builds a *lifecycle wired for fast tests, with the delete poller enabled.
	// Callers layer Desired on top via g.r.DeleteState and provide the per-test delete/read
	// closures.
	fastDeleteLifecycle := func(del, read View) *lifecycle {
		return &lifecycle{
			r: &Resource{
				Delete: del,
				Read:   read,
				DeleteState: &DeleteStateOptions{
					RetryDelay: fastRetryDelay,
				},
			},
		}
	}

	t.Run("deletes once and completes when read reports the resource gone", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				return nil
			},
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				return avngen.Error{Status: http.StatusNotFound}
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, g.deleteState(t.Context(), nil))
		require.Equal(t, 1, deletes)
		require.Equal(t, 1, reads)
	})

	t.Run("terminal delete failure stops before read without retrying", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		deleteError := fmt.Errorf("unresolved peering region: %w", ErrDeleteStateFailed)
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				return deleteError
			},
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				return ErrNotFound
			},
		)

		err := g.deleteState(t.Context(), nil)
		require.ErrorIs(t, err, ErrDeleteStateFailed)
		require.Equal(t, deleteError, err)
		require.Equal(t, 1, deletes)
		require.Zero(t, reads, "Read must not resolve a different object after Delete rejected its key")
	})

	t.Run("polls read until the desired state is reached", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "DELETING"})

		deletes, reads := 0, 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				return nil
			},
			func(_ context.Context, _ avngen.Client, rd ResourceData) error {
				reads++
				if reads >= 3 {
					require.NoError(t, rd.Set("status", "DELETED"))
				}
				return nil
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, g.deleteState(t.Context(), rd))
		require.Equal(t, 3, reads)
		require.Equal(t, 1, deletes, "delete must be issued once after it succeeds; only read polls after")
	})

	t.Run("completes when the attribute matches any desired value", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "DELETING"})

		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, rd ResourceData) error {
				return rd.Set("status", "DELETED_BY_PEER")
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED", "DELETED_BY_PEER"}

		require.NoError(t, g.deleteState(t.Context(), rd))
	})

	t.Run("not-found-only polls read until the resource is gone", func(t *testing.T) {
		t.Parallel()

		reads := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				if reads >= 3 {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil // Still present; no attribute conditions, so keep polling until 404.
			},
		)
		// fastDeleteLifecycle has no Desired conditions, so a 404 is the only terminal.

		require.NoError(t, g.deleteState(t.Context(), nil))
		require.Equal(t, 3, reads)
	})

	t.Run("re-issues delete every attempt, ignoring its error, until the desired state", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "DELETING"})

		deletes := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				// Delete keeps failing with a conflict; the error is ignored and Delete is re-issued.
				return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
			},
			func(_ context.Context, _ avngen.Client, rd ResourceData) error {
				if deletes >= 3 {
					return rd.Set("status", "DELETED")
				}
				return nil
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, g.deleteState(t.Context(), rd))
		require.Equal(t, 3, deletes, "delete must be re-issued on every attempt, its error ignored")
	})

	t.Run("ignores delete errors and completes once read reports the resource gone", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				return avngen.Error{Status: http.StatusForbidden, Message: "forbidden"}
			},
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				if reads >= 2 {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil
			},
		)
		// No Desired conditions, so a 404 is the only terminal.

		require.NoError(t, g.deleteState(t.Context(), nil))
		require.Equal(t, 2, deletes, "delete errors are ignored and delete is re-issued each attempt")
	})

	t.Run("stops re-issuing delete once it succeeds after earlier conflicts", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "DELETING"})

		deletes := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				if deletes < 3 {
					// Conflicts while dependents detach; retried until it goes through.
					return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
				}
				return nil // Third call succeeds; Delete must not be issued again.
			},
			func(_ context.Context, _ avngen.Client, rd ResourceData) error {
				// Terminal state is reached only after Delete has succeeded.
				if deletes >= 3 {
					return rd.Set("status", "DELETED")
				}
				return nil
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, g.deleteState(t.Context(), rd))
		require.Equal(t, 3, deletes, "delete is re-issued only until it succeeds, then read polls alone")
	})

	t.Run("clears the delete error once delete succeeds", func(t *testing.T) {
		t.Parallel()

		deletes := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				deletes++
				if deletes == 1 {
					return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
				}
				return nil // Succeeds from the second call onward.
			},
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				return nil // Resource never disappears, so the poll runs until the deadline.
			},
		)
		// No Desired conditions, so the only terminal is a 404 that never comes.

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := g.deleteState(ctx, nil)

		// Delete succeeded after the first conflict, so the stale conflict must not be surfaced:
		// only the context deadline remains.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		var apiErr avngen.Error
		require.NotErrorAs(t, err, &apiErr, "delete error must be cleared once delete succeeds")
	})

	t.Run("retries until the context deadline when the desired state is never reached", func(t *testing.T) {
		t.Parallel()

		rd := newFakeData(map[string]any{"status": "DELETING"})

		reads := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				return nil // Never transitions to DELETED, so the poll runs until ctx is cancelled.
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		// The fixed retry delay is fastRetryDelay (1µs), so a 300ms window comfortably allows many
		// polls before the deadline.
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err := g.deleteState(ctx, rd)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Greater(t, reads, 1, "must keep polling until the deadline rather than giving up early")
	})

	t.Run("surfaces the last delete error when the poll times out", func(t *testing.T) {
		t.Parallel()

		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
			},
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				return nil // Resource stays present, so the delete conflict keeps recurring until timeout.
			},
		)
		// No Desired conditions, so the only terminal is a 404 that never comes.

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := g.deleteState(ctx, nil)

		// Both the context deadline and the underlying delete conflict must be inspectable, so the
		// user sees why the delete never completed rather than only a bare context deadline.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		var apiErr avngen.Error
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, http.StatusConflict, apiErr.Status)
	})

	t.Run("does not retry on a non-retryable read error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		reads := 0
		g := fastDeleteLifecycle(
			func(_ context.Context, _ avngen.Client, _ ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ ResourceData) error {
				reads++
				return boom
			},
		)
		g.r.DeleteState.Attribute = "status"
		g.r.DeleteState.Desired = []string{"DELETED"}

		err := g.deleteState(t.Context(), nil)
		require.ErrorIs(t, err, boom)
		require.Equal(t, 1, reads, "non-retryable errors must not trigger retries")
	})

	t.Run("keeps outer warnings and merges only last try warnings", func(t *testing.T) {
		var got []Warning

		outerCtx := WithWarnings(t.Context(), func(w Warning) { got = append(got, w) })
		AddWarning(outerCtx, "outer-1", "detail")

		rd := newFakeData(map[string]any{"status": "DELETING"})

		warningsByTry := [][]Warning{
			{{Summary: "try-1", Detail: "detail"}},
			{{Summary: "try-2", Detail: "detail"}},
		}

		reads := 0
		g := &lifecycle{
			r: &Resource{
				Delete: func(_ context.Context, _ avngen.Client, _ ResourceData) error { return nil },
				Read: func(ctx context.Context, _ avngen.Client, rd ResourceData) error {
					reads++
					addWarnings(ctx, warningsByTry[reads-1]...)
					if reads >= 2 {
						return rd.Set("status", "DELETED")
					}
					return nil
				},
				DeleteState: &DeleteStateOptions{
					Attribute:  "status",
					Desired:    []string{"DELETED"},
					RetryDelay: fastRetryDelay,
				},
			},
		}

		err := g.deleteState(outerCtx, rd)

		require.NoError(t, err)
		require.Equal(t, 2, reads)
		require.Equal(t, []Warning{
			{Summary: "outer-1", Detail: "detail"},
			{Summary: "try-2", Detail: "detail"},
		}, got)
	})
}
