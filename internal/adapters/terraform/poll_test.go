package terraform

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPoll(t *testing.T) {
	t.Parallel()

	t.Run("retries until done", func(t *testing.T) {
		t.Parallel()

		attempts := 0
		err := poll(t.Context(), time.Microsecond, func(context.Context) (pollResult, error) {
			attempts++
			if attempts < 3 {
				return pollRetry, errors.New("not yet")
			}
			return pollDone, nil
		})
		require.NoError(t, err)
		require.Equal(t, 3, attempts)
	})

	t.Run("returns the bare cause when the last retry has no error", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := poll(ctx, time.Microsecond, func(context.Context) (pollResult, error) {
			return pollRetry, nil
		})
		require.Equal(t, context.Canceled, err)
	})

	t.Run("stops on fail", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		attempts := 0
		err := poll(t.Context(), time.Microsecond, func(context.Context) (pollResult, error) {
			attempts++
			return pollFail, boom
		})
		require.Equal(t, boom, err)
		require.Equal(t, 1, attempts)
	})

	t.Run("wraps the last error on timeout", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()

		var last error
		attempts := 0
		err := poll(ctx, time.Microsecond, func(context.Context) (pollResult, error) {
			attempts++
			last = fmt.Errorf("attempt %d", attempts)
			return pollRetry, last
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, last)
		require.Greater(t, attempts, 1)
	})
}
