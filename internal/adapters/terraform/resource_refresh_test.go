package terraform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceAdapter_refreshState(t *testing.T) {
	// Use short retry delays so the poll delay stays in the microsecond range.
	const fastRetryDelay = time.Microsecond

	// fastAdapter builds a *resourceAdapter wired for fast tests: short retry delay. Per-test config
	// (RefreshState, RefreshState.Delay, etc.) is layered on top of the returned adapter's
	// resource by the caller.
	fastAdapter := func(read func(ctx context.Context, client avngen.Client, rd protocore.ResourceData) error) *resourceAdapter {
		return &resourceAdapter{
			resource: ResourceOptions{
				Read:         read,
				RefreshState: &RefreshStateOptions{retryDelay: fastRetryDelay},
			},
		}
	}

	// stateSchema is a minimal schema used by tests that exercise RefreshState conditions.
	stateSchema := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"state": {Type: protocore.SchemaTypeString},
		},
	}

	warning := func(summary string) diag.Diagnostic {
		return diag.NewWarningDiagnostic(summary, "detail")
	}

	t.Run("keeps outer warnings and merges only last try warnings", func(t *testing.T) {
		var target diag.Diagnostics

		outerCtx := WithWarnings(t.Context(), &target)
		protocore.AddWarning(outerCtx, "outer-1", "detail")
		protocore.AddWarning(outerCtx, "outer-2", "detail")

		warningsByTry := [][]diag.Diagnostic{
			{warning("try-1-a"), warning("try-1-b")},
			{warning("try-2-a"), warning("try-2-b")},
		}

		attempts := 0
		a := &resourceAdapter{
			resource: ResourceOptions{
				RefreshState: &RefreshStateOptions{retryDelay: fastRetryDelay},
				Read: func(ctx context.Context, _ avngen.Client, _ protocore.ResourceData) error {
					attempts++
					for _, w := range warningsByTry[attempts-1] {
						protocore.AddWarning(ctx, w.Summary(), w.Detail())
					}

					if attempts == 1 {
						return avngen.Error{Status: http.StatusNotFound, Message: "not ready"}
					}

					return nil
				},
			},
		}

		err := a.refreshState(outerCtx, nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
		require.Equal(t, 4, target.WarningsCount())
		require.True(t, target.Contains(warning("outer-1")))
		require.True(t, target.Contains(warning("outer-2")))
		require.True(t, target.Contains(warning("try-2-a")))
		require.True(t, target.Contains(warning("try-2-b")))
		require.False(t, target.Contains(warning("try-1-a")))
		require.False(t, target.Contains(warning("try-1-b")))
	})

	t.Run("returns nil when read succeeds on the first try", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})

		err := a.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 1, attempts)
	})

	t.Run("does not retry on a non-retryable error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return boom
		})

		err := a.refreshState(t.Context(), nil)

		require.ErrorIs(t, err, boom)
		require.Equal(t, 1, attempts, "non-retryable errors must not trigger retries")
	})

	t.Run("retries on 404 then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			if attempts < 3 {
				return avngen.Error{Status: http.StatusNotFound, Message: "not ready"}
			}
			return nil
		})

		err := a.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 3, attempts)
	})

	t.Run("retries on wrapped ErrNotFound then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			if attempts == 1 {
				return fmt.Errorf("lookup: %w", protocore.ErrNotFound)
			}
			return nil
		})

		err := a.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
	})

	t.Run("retries on 403 then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			if attempts == 1 {
				return avngen.Error{Status: http.StatusForbidden, Message: "eventual consistency"}
			}
			return nil
		})

		err := a.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
	})

	t.Run("retries an unknown value until a desired value is reached", func(t *testing.T) {
		t.Parallel()

		// An unlisted backend state is pending rather than an implicit failure.
		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{"state": "FUTURE_STATE"}),
		)
		require.NoError(t, err)

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, rd protocore.ResourceData) error {
			attempts++
			if attempts >= 2 {
				require.NoError(t, rd.Set("state", "ACTIVE"))
			}
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{retryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE"}}

		err = a.refreshState(t.Context(), rd)

		require.NoError(t, err)
		require.Equal(t, 2, attempts)
		require.Equal(t, "ACTIVE", rd.Get("state"))
	})

	t.Run("accepts any desired value", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{"state": "PENDING_PEER"}),
		)
		require.NoError(t, err)

		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{retryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE", "PENDING_PEER"}}

		err = a.refreshState(t.Context(), rd)

		require.NoError(t, err)
	})

	t.Run("checks the configured attribute", func(t *testing.T) {
		t.Parallel()

		statusSchema := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"status": {Type: protocore.SchemaTypeString},
			},
		}
		rd, err := protocore.NewData(
			statusSchema,
			nil,
			protocore.WithState(map[string]any{"status": "ACTIVE"}),
		)
		require.NoError(t, err)

		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{retryDelay: fastRetryDelay, Attribute: "status", Desired: []string{"ACTIVE"}}

		err = a.refreshState(t.Context(), rd)

		require.NoError(t, err)
	})

	t.Run("keeps a missing attribute pending even when desired contains its zero value", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{}),
		)
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			cancel()
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{retryDelay: fastRetryDelay, Attribute: "state", Desired: []string{""}}

		err = a.refreshState(ctx, rd)

		require.ErrorIs(t, err, context.Canceled)
		require.GreaterOrEqual(t, attempts, 1)
	})

	t.Run("fails immediately on a configured failed value", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{"state": "ERROR"}),
		)
		require.NoError(t, err)

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{
			retryDelay: fastRetryDelay,
			Attribute:  "state",
			Desired:    []string{"ACTIVE"},
			Failed:     []string{"ERROR"},
		}

		err = a.refreshState(t.Context(), rd)

		require.ErrorIs(t, err, protocore.ErrRefreshStateFailed)
		require.Equal(t, 1, attempts)
		require.Contains(t, err.Error(), "\"state\" is `ERROR`")
	})

	t.Run("failed values take precedence over desired values", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{"state": "ERROR"}),
		)
		require.NoError(t, err)

		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			return nil
		})
		a.resource.RefreshState = &RefreshStateOptions{
			retryDelay: fastRetryDelay,
			Attribute:  "state",
			Desired:    []string{"ACTIVE", "ERROR"},
			Failed:     []string{"ERROR"},
		}

		err = a.refreshState(t.Context(), rd)

		require.ErrorIs(t, err, protocore.ErrRefreshStateFailed)
		require.Contains(t, err.Error(), `"state"`)
	})

	t.Run("retries until the context deadline when the desired state is never reached", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(
			stateSchema,
			nil,
			protocore.WithState(map[string]any{"state": "PENDING"}),
		)
		require.NoError(t, err)

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil // Never transitions to ACTIVE, so the poll runs until ctx is cancelled.
		})
		a.resource.RefreshState = &RefreshStateOptions{retryDelay: fastRetryDelay, Attribute: "state", Desired: []string{"ACTIVE"}}

		// The fixed retry delay is fastRetryDelay (1µs), so a 300ms window comfortably allows many
		// attempts before the deadline.
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err = a.refreshState(ctx, rd)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Greater(t, attempts, 1, "must keep polling until the deadline rather than giving up early")
	})

	t.Run("retries when RefreshState.Check fails, then succeeds", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})
		a.resource.RefreshState.Check = func(_ protocore.ResourceData) error {
			if attempts < 3 {
				return errors.New("not converged")
			}
			return nil
		}

		err := a.refreshState(t.Context(), nil)

		require.NoError(t, err)
		require.Equal(t, 3, attempts)
	})

	t.Run("stops when RefreshState.Check reports a failed state", func(t *testing.T) {
		t.Parallel()

		unexpectedRetry := errors.New("unexpected retry")
		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			if attempts > 1 {
				return unexpectedRetry
			}
			return nil
		})
		a.resource.RefreshState.Check = func(_ protocore.ResourceData) error {
			return fmt.Errorf("custom check: %w", protocore.ErrRefreshStateFailed)
		}

		err := a.refreshState(t.Context(), nil)

		require.ErrorIs(t, err, protocore.ErrRefreshStateFailed)
		require.NotErrorIs(t, err, protocore.ErrRefreshStateDesired)
		require.NotErrorIs(t, err, unexpectedRetry)
		require.Equal(t, 1, attempts)
	})

	t.Run("retries until the context deadline when RefreshState.Check never passes", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})
		a.resource.RefreshState.Check = func(_ protocore.ResourceData) error {
			return errors.New("password is not available yet")
		}

		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err := a.refreshState(ctx, nil)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, "password is not available yet")
		require.Greater(t, attempts, 1, "must keep polling until the deadline rather than giving up early")
	})

	t.Run("returns ctx error when RefreshState.Delay is interrupted by ctx cancellation", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})
		a.resource.RefreshState.Delay = time.Hour

		err := a.refreshState(ctx, nil)

		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, 0, attempts, "read must not be called when ctx is cancelled during RefreshState.Delay")
	})

	t.Run("applies RefreshState.Delay before the first attempt", func(t *testing.T) {
		t.Parallel()

		const refreshStateDelay = 25 * time.Millisecond

		attempts := 0
		a := fastAdapter(func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
			attempts++
			return nil
		})
		a.resource.RefreshState.Delay = refreshStateDelay

		start := time.Now()
		err := a.refreshState(t.Context(), nil)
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
		{name: "ErrNotFound sentinel", err: protocore.ErrNotFound, want: true},
		{name: "wrapped ErrNotFound", err: fmt.Errorf("lookup: %w", protocore.ErrNotFound), want: true},
		{name: "avngen 404", err: avngen.Error{Status: http.StatusNotFound}, want: true},
		{name: "wrapped avngen 404", err: fmt.Errorf("api: %w", avngen.Error{Status: http.StatusNotFound}), want: true},
		{name: "avngen 403", err: avngen.Error{Status: http.StatusForbidden}, want: true},
		{name: "wrapped avngen 403", err: fmt.Errorf("api: %w", avngen.Error{Status: http.StatusForbidden}), want: true},
		{name: "ErrRefreshStateDesired sentinel", err: protocore.ErrRefreshStateDesired, want: true},
		{name: "wrapped ErrRefreshStateDesired", err: fmt.Errorf("mismatch: %w", protocore.ErrRefreshStateDesired), want: true},
		{name: "ErrRefreshStateFailed sentinel", err: protocore.ErrRefreshStateFailed, want: false},
		{name: "wrapped ErrRefreshStateFailed", err: fmt.Errorf("failed: %w", protocore.ErrRefreshStateFailed), want: false},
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
