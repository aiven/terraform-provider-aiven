package protocore

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// forever accepts a cached result of any age.
const forever = time.Duration(math.MaxInt64)

// keep caches every result of fn.
func keep(fn func() (int, error)) func() (int, bool, error) {
	return func() (int, bool, error) {
		v, err := fn()
		return v, true, err
	}
}

func TestCacheDoOnce(t *testing.T) {
	var incr int64
	var once doOnce[int]

	fn := func() {
		val, err := once.Do(forever, time.Now, keep(func() (int, error) {
			atomic.AddInt64(&incr, 1)
			return 1, nil
		}), "key1")
		require.NoError(t, err)
		assert.Equal(t, 1, val)
	}

	var wg sync.WaitGroup
	for range 3 {
		wg.Go(fn)
	}
	wg.Wait()

	// Called only once
	assert.Equal(t, int64(1), incr)
}

func TestCacheDoOnceSkipsErrors(t *testing.T) {
	var once doOnce[int]
	_, err := once.Do(forever, time.Now, keep(func() (int, error) { return 0, assert.AnError }), "key")
	require.ErrorIs(t, err, assert.AnError)

	val, err := once.Do(forever, time.Now, keep(func() (int, error) { return 1, nil }), "key")
	require.NoError(t, err)
	assert.Equal(t, 1, val)
}

func TestCacheDoOnceStore(t *testing.T) {
	var once doOnce[int]
	once.Store(42, time.Now(), "project", "service")

	val, err := once.Do(forever, time.Now, keep(func() (int, error) {
		t.Fatal("fn must not be called for a stored key")
		return 0, nil
	}), "project", "service")
	require.NoError(t, err)
	assert.Equal(t, 42, val)

	once.Forget("project", "service")
	val, err = once.Do(forever, time.Now, keep(func() (int, error) { return 7, nil }), "project", "service")
	require.NoError(t, err)
	assert.Equal(t, 7, val)
}

// A result is fresh for maxAge after fn returns: a slow fn doesn't hand back a result that's already old.
func TestCacheDoOnceExpires(t *testing.T) {
	var once doOnce[int]
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	calls := 0
	slowRead := keep(func() (int, error) {
		calls++
		now = now.Add(2 * time.Minute)
		return calls, nil
	})

	val, _ := once.Do(time.Minute, clock, slowRead, "key")
	require.Equal(t, 1, val)
	now = now.Add(59 * time.Second)
	val, _ = once.Do(time.Minute, clock, slowRead, "key")
	require.Equal(t, 1, val, "59s after the read returned: fresh")
	now = now.Add(time.Second)
	val, _ = once.Do(time.Minute, clock, slowRead, "key")
	require.Equal(t, 2, val, "a minute old: read again")
}

// A result fn doesn't keep isn't cached, and drops the stale one: the next call reads again.
func TestCacheDoOnceKeep(t *testing.T) {
	var once doOnce[int]
	now := time.Now()
	clock := func() time.Time { return now }
	once.Store(1, now, "key")
	now = now.Add(time.Hour)

	drop := func() (int, bool, error) { return 2, false, nil }
	val, err := once.Do(time.Minute, clock, drop, "key")
	require.NoError(t, err)
	require.Equal(t, 2, val)
	_, cached := once.results.Load("key")
	require.False(t, cached)
}
