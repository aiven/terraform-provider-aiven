package protocore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"
)

func lifecycleTestTypeName(t *testing.T) string {
	t.Helper()
	return strings.ReplaceAll(t.Name(), "/", "_")
}

type checkpointRecorder struct {
	calls int
	ids   []string
}

func (s *checkpointRecorder) checkpoint(d ResourceData) Checkpoint {
	return func() {
		s.calls++
		s.ids = append(s.ids, d.ID())
	}
}

func fastRefreshState() *RefreshStateOptions {
	return &RefreshStateOptions{RetryDelay: time.Millisecond}
}

// newTestHub completes r, see completeTestResource, and returns a Hub with its own cache.
func newTestHub(t *testing.T, r *Resource) *Hub {
	t.Helper()
	completeTestResource(t, r)
	return New(nil, &Cache{})
}

// completeTestResource adds a test schema and a no-op Create where r lacks them, and checks r.
func completeTestResource(t *testing.T, r *Resource) {
	t.Helper()
	if r.Schema == nil {
		r.Schema = testSchema(r)
	}
	if r.Create == nil && !r.DataSource {
		r.Create = func(context.Context, avngen.Client, ResourceData) error { return nil }
	}
	require.NoError(t, r.Check())
}

// testSchema has string attributes for "id" and every field r names.
func testSchema(r *Resource) *Schema {
	names := append([]string{idField}, r.IdentityFields...)
	if r.RefreshState != nil && r.RefreshState.Attribute != "" {
		names = append(names, r.RefreshState.Attribute)
	}
	if r.DeleteState != nil && r.DeleteState.Attribute != "" {
		names = append(names, r.DeleteState.Attribute)
	}
	if len(r.RequireServiceReady) > 0 {
		names = append(names, "project", "service_name")
	}
	if r.Conflict != nil {
		names = slices.Concat(names, r.Conflict.Parent, r.Conflict.Keys)
	}
	sch := &Schema{Type: SchemaTypeObject, Properties: make(map[string]*Schema)}
	for _, name := range names {
		sch.Properties[name] = &Schema{Type: SchemaTypeString}
	}
	return sch
}

// listed is a ConflictOptions.Load that reports the resource as existing if exists says so.
func listed(exists func(d ResourceData) bool) func(context.Context, avngen.Client, ResourceData) (func(ResourceData) bool, error) {
	return func(context.Context, avngen.Client, ResourceData) (func(ResourceData) bool, error) {
		return exists, nil
	}
}

func TestRetryNotFound(t *testing.T) {
	t.Parallel()

	notFound := avngen.Error{Status: http.StatusNotFound}
	tests := []struct {
		name         string
		errs         []error
		wantErr      error
		wantAttempts int
	}{
		{name: "succeeds first try", errs: []error{nil}, wantAttempts: 1},
		{name: "succeeds after 404s", errs: []error{notFound, ErrNotFound, nil}, wantAttempts: 3},
		{name: "gives up after retries", errs: []error{notFound, notFound, notFound, nil}, wantErr: notFound, wantAttempts: 3},
		{name: "does not retry other errors", errs: []error{ErrMultiple, nil}, wantErr: ErrMultiple, wantAttempts: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			attempts := 0
			read := retryNotFound(func(context.Context, avngen.Client, ResourceData) error {
				attempts++
				return tt.errs[attempts-1]
			}, time.Microsecond)

			err := read(t.Context(), nil, nil)
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
			require.Equal(t, tt.wantAttempts, attempts)
		})
	}
}

func TestRetryNotFoundTimeout(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	notFound := avngen.Error{Status: http.StatusNotFound}
	read := retryNotFound(func(context.Context, avngen.Client, ResourceData) error {
		return notFound
	}, time.Hour)

	err := read(ctx, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.True(t, IsNotFound(err), "reports the 404: %v", err)
}

func TestLifecycleCreate(t *testing.T) {
	t.Parallel()

	// The tool saves d after Create returns: there is no later step to fail.
	t.Run("success without RefreshState doesn't checkpoint", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read:     func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				return d.SetID("created")
			},
		}
		h := newTestHub(t, r)
		d := newFakeData(nil)
		rec := &checkpointRecorder{}

		require.NoError(t, h.Create(t.Context(), r, d, rec.checkpoint(d)))
		require.Zero(t, rec.calls)
		require.Equal(t, "created", d.ID())
	})

	t.Run("failed Create with ID saves once", func(t *testing.T) {
		t.Parallel()

		createErr := errors.New("create failed")
		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read:     func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.SetID("half-created"))
				return createErr
			},
		}
		h := newTestHub(t, r)
		d := newFakeData(nil)
		rec := &checkpointRecorder{}

		require.ErrorIs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), createErr)
		require.Equal(t, 1, rec.calls)
		require.Equal(t, []string{"half-created"}, rec.ids)
	})

	t.Run("failed Create without ID does not save", func(t *testing.T) {
		t.Parallel()

		createErr := errors.New("create failed")
		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			IdentityFields: []string{"project", "name"},
			Read:           func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return createErr
			},
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "n"})
		rec := &checkpointRecorder{}

		require.ErrorIs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), createErr)
		require.Zero(t, rec.calls)
	})
}

func TestLifecycleCreateRefreshError(t *testing.T) {
	t.Parallel()

	refreshErr := errors.New("refresh failed")

	t.Run("saves ID from IdentityFields before refresh", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			IdentityFields: []string{"project", "name"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return refreshErr
			},
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.Set("project", "proj"))
				require.NoError(t, d.Set("name", "item"))
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(nil)
		rec := &checkpointRecorder{}

		var re *Error
		require.ErrorAs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.ErrorIs(t, re, refreshErr)
		require.Equal(t, 1, rec.calls)
		require.Equal(t, []string{"proj/item"}, rec.ids)
	})

	t.Run("saves again when Read assigns a server ID", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			IdentityFields: []string{"project", "server_id"},
			Read: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				if d.ID() == "" {
					require.NoError(t, d.Set("server_id", "srv-1"))
					require.NoError(t, d.SetID("proj", "srv-1"))
				}
				return refreshErr
			},
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.Set("project", "proj"))
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(nil)
		rec := &checkpointRecorder{}

		var re *Error
		require.ErrorAs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.Equal(t, 1, rec.calls)
		require.Equal(t, []string{"proj/srv-1"}, rec.ids)
	})
}

func TestLifecycleCreateAlreadyExistsAdopt(t *testing.T) {
	t.Parallel()

	conflict409 := avngen.Error{Status: http.StatusConflict, Message: "busy"}
	alreadyExists409 := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}

	t.Run("409 counts as success and refresh runs", func(t *testing.T) {
		t.Parallel()

		refreshCalls := 0
		r := &Resource{
			TypeName:      lifecycleTestTypeName(t),
			AlreadyExists: AlreadyExistsAdopt,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				refreshCalls++
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return alreadyExists409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		require.NoError(t, h.Create(t.Context(), r, d, rec.checkpoint(d)))
		require.Equal(t, 1, refreshCalls)
	})

	t.Run("any 409 adopts including non-already-exists message", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:      lifecycleTestTypeName(t),
			AlreadyExists: AlreadyExistsAdopt,
			Read:          func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return conflict409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		require.NoError(t, h.Create(t.Context(), r, newFakeData(nil), nil))
	})

	t.Run("failed refresh does not checkpoint", func(t *testing.T) {
		t.Parallel()

		refreshErr := errors.New("refresh failed")
		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			AlreadyExists:  AlreadyExistsAdopt,
			IdentityFields: []string{"id"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return refreshErr
			},
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.SetID("adopted"))
				return alreadyExists409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		var re *Error
		d := newFakeData(nil)
		require.ErrorAs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.Zero(t, rec.calls)
	})
}

func TestLifecycleCreateAlreadyExistsUpsert(t *testing.T) {
	t.Parallel()

	alreadyExists409 := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}
	refreshErr := errors.New("refresh failed")

	t.Run("failed refresh does not save", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			AlreadyExists:  AlreadyExistsUpsert,
			IdentityFields: []string{"id"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return refreshErr
			},
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.SetID("upserted"))
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		var re *Error
		d := newFakeData(nil)
		require.ErrorAs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.Zero(t, rec.calls)
	})

	t.Run("409 fails Create", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:      lifecycleTestTypeName(t),
			AlreadyExists: AlreadyExistsUpsert,
			Read:          func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return alreadyExists409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		err := h.Create(t.Context(), r, d, rec.checkpoint(d))
		require.Error(t, err)
		require.ErrorAs(t, err, &alreadyExists409)
		require.Zero(t, rec.calls)
	})
}

func TestLifecycleCreateAlreadyExistsConflict(t *testing.T) {
	t.Parallel()

	typeName := lifecycleTestTypeName(t)
	alreadyExists409 := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}
	refreshErr := errors.New("refresh failed")

	conflictOpts := func(load func(ResourceData) bool) *ConflictOptions {
		return &ConflictOptions{
			Parent: []string{"project"},
			Keys:   []string{"name"},
			Load: func(context.Context, avngen.Client, ResourceData) (func(ResourceData) bool, error) {
				return load, nil
			},
		}
	}

	t.Run("Load reports existing resource", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:      typeName + "_load_exists",
			AlreadyExists: AlreadyExistsConflict,
			Conflict: conflictOpts(func(d ResourceData) bool {
				return d.Get("name") == "taken"
			}),
			Read:         func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create:       func(context.Context, avngen.Client, ResourceData) error { return nil },
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "taken"})
		rec := &checkpointRecorder{}

		err := h.Create(t.Context(), r, d, rec.checkpoint(d))
		require.ErrorIs(t, err, ErrConflict)
		require.Zero(t, rec.calls)
	})

	t.Run("already-exists 409 counts as created", func(t *testing.T) {
		t.Parallel()

		refreshCalls := 0
		r := &Resource{
			TypeName:      typeName + "_409_created",
			AlreadyExists: AlreadyExistsConflict,
			Conflict: conflictOpts(func(ResourceData) bool {
				return false
			}),
			Read: func(context.Context, avngen.Client, ResourceData) error {
				refreshCalls++
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return alreadyExists409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "new"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.Equal(t, 1, refreshCalls)
	})

	t.Run("already-exists 409 with failed refresh saves nothing", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:       typeName + "_409_refresh_fail",
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Conflict: conflictOpts(func(ResourceData) bool {
				return false
			}),
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return refreshErr
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return alreadyExists409
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}
		d := newFakeData(map[string]any{"project": "p", "name": "n"})

		var re *Error
		require.ErrorAs(t, h.Create(t.Context(), r, d, rec.checkpoint(d)), &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.Zero(t, rec.calls)
	})

	t.Run("failed Create without ID releases keys", func(t *testing.T) {
		t.Parallel()

		createErr := errors.New("create failed")
		r := &Resource{
			TypeName:      typeName + "_failed_releases_keys",
			AlreadyExists: AlreadyExistsConflict,
			Conflict:      conflictOpts(func(ResourceData) bool { return false }),
			Read:          func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create:        func(context.Context, avngen.Client, ResourceData) error { return createErr },
			RefreshState:  fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "db1"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), createErr)
		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), createErr, "the keys are free")
	})

	t.Run("failed Create with ID keeps keys", func(t *testing.T) {
		t.Parallel()

		uniqueType := typeName + "_keep_keys"
		createErr := errors.New("create failed")
		opts := conflictOpts(func(ResourceData) bool { return false })
		r := &Resource{
			TypeName:      uniqueType,
			AlreadyExists: AlreadyExistsConflict,
			Conflict:      opts,
			Read:          func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.SetID("half"))
				return createErr
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "db1"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), createErr)
		err := h.Create(t.Context(), r, d, nil)
		require.ErrorIs(t, err, ErrConflict)
	})
}

func TestLifecycleUpdate(t *testing.T) {
	t.Parallel()

	refreshErr := errors.New("refresh failed")

	t.Run("ErrNoChanges without refresh or save", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read:     func(context.Context, avngen.Client, ResourceData) error { return nil },
			Update: func(context.Context, avngen.Client, ResourceData) error {
				return ErrNoChanges
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		changed, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
		require.NoError(t, err)
		require.False(t, changed)
		require.Zero(t, rec.calls)
	})

	// The update was sent: an ErrNoChanges from the refresh is a failure, not "nothing to send".
	t.Run("ErrNoChanges after the write is a refresh failure", func(t *testing.T) {
		t.Parallel()

		refresh := fastRefreshState()
		refresh.Check = func(ResourceData) error { return fmt.Errorf("odd check: %w", ErrNoChanges) }
		r := &Resource{
			TypeName:     lifecycleTestTypeName(t),
			Read:         func(context.Context, avngen.Client, ResourceData) error { return nil },
			Update:       func(context.Context, avngen.Client, ResourceData) error { return nil },
			RefreshState: refresh,
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		changed, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
		var e *Error
		require.ErrorAs(t, err, &e)
		require.Equal(t, KindRefreshFailed, e.Kind)
		require.False(t, changed)
		require.Equal(t, 1, rec.calls, "the applied update is saved")
	})

	t.Run("failed Update view neither saves nor refreshes", func(t *testing.T) {
		t.Parallel()

		updateErr := avngen.Error{Status: http.StatusBadRequest, Message: "invalid"}
		reads := 0
		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read: func(context.Context, avngen.Client, ResourceData) error {
				reads++
				return nil
			},
			Update:       func(context.Context, avngen.Client, ResourceData) error { return updateErr },
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		changed, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
		require.ErrorIs(t, err, updateErr)
		require.False(t, changed)
		require.Zero(t, reads)
		require.Zero(t, rec.calls)
	})

	t.Run("nil Update still refreshes", func(t *testing.T) {
		t.Parallel()

		refreshCalls := 0
		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read: func(context.Context, avngen.Client, ResourceData) error {
				refreshCalls++
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		rec := &checkpointRecorder{}

		d := newFakeData(nil)
		changed, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, 1, refreshCalls)
		require.Equal(t, 1, rec.calls)
	})

	t.Run("refresh failure returns KindRefreshFailed after one save", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return refreshErr
			},
			Update: func(context.Context, avngen.Client, ResourceData) error {
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(nil)
		require.NoError(t, d.SetID("stable"))
		rec := &checkpointRecorder{}

		var re *Error
		_, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
		require.ErrorAs(t, err, &re)
		require.Equal(t, KindRefreshFailed, re.Kind)
		require.ErrorIs(t, re, refreshErr)
		require.Equal(t, 1, rec.calls)
	})
}

// Terraform creates resources in parallel: of those with one identity, only one reaches the API.
func TestLifecycleCreateConcurrently(t *testing.T) {
	t.Parallel()

	const n = 10
	run := func(t *testing.T, name func(i int) string) (created int32, errs []error) {
		var calls atomic.Int32
		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Conflict: &ConflictOptions{
				Parent: []string{"project"},
				Keys:   []string{"name"},
				Load:   listed(func(ResourceData) bool { return false }),
			},
			Read: func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(context.Context, avngen.Client, ResourceData) error {
				calls.Add(1)
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)

		start := make(chan struct{})
		errs = make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				d := newFakeData(map[string]any{"project": "p", "name": name(i)})
				<-start
				errs[i] = h.Create(t.Context(), r, d, nil)
			})
		}
		close(start)
		wg.Wait()
		return calls.Load(), errs
	}

	t.Run("same identity", func(t *testing.T) {
		t.Parallel()

		created, errs := run(t, func(int) string { return "orders" })
		require.Equal(t, int32(1), created)
		failed := 0
		for _, err := range errs {
			if err != nil {
				require.ErrorIs(t, err, ErrConflict)
				failed++
			}
		}
		require.Equal(t, n-1, failed)
	})

	t.Run("distinct identities", func(t *testing.T) {
		t.Parallel()

		created, errs := run(t, func(i int) string { return fmt.Sprint("topic-", i) })
		require.Equal(t, int32(n), created)
		for _, err := range errs {
			require.NoError(t, err)
		}
	})
}
