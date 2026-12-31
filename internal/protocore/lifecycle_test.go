package protocore

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/mock"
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
	sch := &Schema{Type: SchemaTypeObject, Properties: make(map[string]*Schema)}
	for _, name := range names {
		sch.Properties[name] = &Schema{Type: SchemaTypeString}
	}
	return sch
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
	t.Run("RefreshStateDisabled doesn't checkpoint", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:             lifecycleTestTypeName(t),
			RefreshStateDisabled: true,
			Read:                 func(context.Context, avngen.Client, ResourceData) error { return nil },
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
	alreadyExists409 := avngen.Error{Status: http.StatusConflict, Message: "Resource Already Exists"}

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

func TestCreateWithConflictCheck(t *testing.T) {
	t.Parallel()

	refused := errors.New("precondition failed")
	var writes int
	r := &Resource{
		TypeName:             lifecycleTestTypeName(t),
		IdentityFields:       []string{"name"},
		AlreadyExists:        AlreadyExistsUpsert,
		RefreshStateDisabled: true,
		CheckConflict: func(context.Context, avngen.Client, ResourceData) error {
			return refused
		},
		Read: func(context.Context, avngen.Client, ResourceData) error {
			return errors.New("unexpected read")
		},
		Create: func(context.Context, avngen.Client, ResourceData) error {
			writes++
			return nil
		},
	}
	h := newTestHub(t, r)
	d := newFakeData(map[string]any{"name": "orders"})
	ctx := t.Context()
	require.ErrorIs(t, h.Create(ctx, r, d, nil), refused)
	require.Zero(t, writes)

	// A refused check leaves the identity free. Only one successful check
	// can claim it until Delete releases it.
	r.CheckConflict = func(context.Context, avngen.Client, ResourceData) error { return nil }
	require.NoError(t, h.Create(ctx, r, d, nil))
	require.ErrorIs(t, h.Create(ctx, r, d, nil), ErrConflict)
	require.Equal(t, 1, writes)
	require.NoError(t, h.Delete(ctx, r, d))
	require.NoError(t, h.Create(ctx, r, d, nil))
	require.Equal(t, 2, writes)

	r.IdentityFields = nil
	require.ErrorContains(t, r.Check(), "CheckConflict requires IdentityFields")
	r.DataSource, r.Create = true, nil
	require.ErrorContains(t, r.Check(), "DataSource can't check for create conflicts")
}

func TestLifecycleCreateConflict(t *testing.T) {
	t.Parallel()

	typeName := lifecycleTestTypeName(t)
	alreadyExists409 := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}
	refreshErr := errors.New("refresh failed")
	notFound := avngen.Error{Status: http.StatusNotFound}

	t.Run("already-exists 409 adopts after the check", func(t *testing.T) {
		t.Parallel()

		reads := 0
		r := &Resource{
			TypeName:       typeName + "_409_created",
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				reads++
				if reads == 1 {
					return notFound
				}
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
		require.Equal(t, 2, reads)
	})

	t.Run("already-exists 409 with failed refresh keeps the checkpoint", func(t *testing.T) {
		t.Parallel()

		reads := 0
		r := &Resource{
			TypeName:       typeName + "_409_refresh_fail",
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				reads++
				if reads == 1 {
					return notFound
				}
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
		require.Equal(t, 1, rec.calls)
	})

	t.Run("already-exists 409 reads even with RefreshStateDisabled", func(t *testing.T) {
		t.Parallel()

		reads := 0
		r := &Resource{
			TypeName:       typeName + "_409_no_refresh",
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				reads++
				if reads == 1 {
					return notFound
				}
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return alreadyExists409
			},
			RefreshStateDisabled: true,
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "n"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.Equal(t, 2, reads)
	})

	t.Run("other 409 fails", func(t *testing.T) {
		t.Parallel()

		busy := avngen.Error{Status: http.StatusConflict, Message: "operation in progress"}
		r := &Resource{
			TypeName:       typeName + "_409_other",
			AlreadyExists:  AlreadyExistsConflict,
			IdentityFields: []string{"project", "name"},
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return notFound
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				return busy
			},
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "n"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), busy)
	})

	t.Run("failed Create without ID keeps keys", func(t *testing.T) {
		t.Parallel()

		// The view may have made the resource before a later call failed, e.g. a password reset.
		createErr := avngen.Error{Status: http.StatusBadRequest, Message: "invalid password"}
		r := &Resource{
			TypeName:       typeName + "_failed_keeps_keys",
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return notFound
			},
			Create:       func(context.Context, avngen.Client, ResourceData) error { return createErr },
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "db1"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), createErr)
		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), ErrConflict)
	})

	readConflict := func(name string, read View, create View) (*Resource, *Hub) {
		r := &Resource{
			TypeName:             typeName + name,
			IdentityFields:       []string{"project", "name"},
			AlreadyExists:        AlreadyExistsConflict,
			Read:                 read,
			Create:               create,
			RefreshStateDisabled: true,
		}
		return r, newTestHub(t, r)
	}
	t.Run("already-exists 409 adopts and keeps keys", func(t *testing.T) {
		t.Parallel()

		made := false
		r, h := readConflict(
			"_read_409",
			func(context.Context, avngen.Client, ResourceData) error {
				if made {
					return nil
				}
				return notFound
			},
			func(context.Context, avngen.Client, ResourceData) error {
				made = true
				return alreadyExists409
			},
		)
		d := newFakeData(map[string]any{"project": "p", "name": "db1"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		made = false
		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), ErrConflict)
	})

	t.Run("Read finds existing resource", func(t *testing.T) {
		t.Parallel()

		created := false
		r, h := readConflict(
			"_read_exists",
			func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.Equal(t, "p/taken", d.ID())
				return nil
			},
			func(context.Context, avngen.Client, ResourceData) error {
				created = true
				return nil
			},
		)
		d := newFakeData(map[string]any{"project": "p", "name": "taken"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), ErrConflict)
		require.False(t, created)
	})

	t.Run("Read 404 creates and keeps the plan", func(t *testing.T) {
		t.Parallel()

		reads := 0
		r, h := readConflict(
			"_read_missing",
			func(_ context.Context, _ avngen.Client, d ResourceData) error {
				reads++
				require.NoError(t, d.Set("name", "from read"))
				return avngen.Error{Status: http.StatusNotFound}
			},
			func(context.Context, avngen.Client, ResourceData) error { return nil },
		)
		d := newFakeData(map[string]any{"project": "p", "name": "new"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.Equal(t, 1, reads)
		require.Equal(t, "new", d.Get("name"))
		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), ErrConflict, "claimed in this process")
	})

	t.Run("Read deleted state counts as missing", func(t *testing.T) {
		t.Parallel()

		created := false
		r := &Resource{
			TypeName:       typeName + "_deleted_state",
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			DeleteState:    &DeleteStateOptions{Attribute: "state", Desired: []string{"DELETED"}},
			Read: func(_ context.Context, _ avngen.Client, d ResourceData) error {
				require.NoError(t, d.Set("state", "DELETED"))
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				created = true
				return nil
			},
			Delete:       func(context.Context, avngen.Client, ResourceData) error { return nil },
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "gone"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.True(t, created)
	})

	t.Run("Read error fails without Create", func(t *testing.T) {
		t.Parallel()

		readErr := avngen.Error{Status: http.StatusForbidden}
		created := false
		r, h := readConflict(
			"_read_error",
			func(context.Context, avngen.Client, ResourceData) error { return readErr },
			func(context.Context, avngen.Client, ResourceData) error {
				created = true
				return nil
			},
		)
		d := newFakeData(map[string]any{"project": "p", "name": "n"})

		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), readErr)
		require.False(t, created)
	})

	t.Run("failed Create with ID keeps keys", func(t *testing.T) {
		t.Parallel()

		uniqueType := typeName + "_keep_keys"
		createErr := errors.New("create failed")
		r := &Resource{
			TypeName:       uniqueType,
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return notFound
			},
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

		r := &Resource{
			TypeName:          lifecycleTestTypeName(t),
			Read:              func(context.Context, avngen.Client, ResourceData) error { return nil },
			Update:            func(context.Context, avngen.Client, ResourceData) error { return nil },
			RefreshState:      fastRefreshState(),
			RefreshStateCheck: func(ResourceData) error { return fmt.Errorf("odd check: %w", ErrNoChanges) },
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

	t.Run("nothing but the timeouts changed", func(t *testing.T) {
		t.Parallel()

		for _, tt := range []struct {
			name       string
			protection bool // the planned termination_protection, false in the state
			hasUpdate  bool
			updates    int
			reads      int
		}{
			{name: "nil Update skips the refresh"},
			{name: "nil Update refreshes when a virtual field changed too", protection: true, reads: 1},
			{name: "Update isn't called", hasUpdate: true},
			{name: "Update runs when another field changed too", hasUpdate: true, protection: true, updates: 1, reads: 1},
		} {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()

				schema := timeoutsTestSchema()
				schema.Properties["termination_protection"] = &Schema{Type: SchemaTypeBool}
				schema.Properties["token"] = &Schema{Type: SchemaTypeString, Computed: true}

				updates, reads := 0, 0
				r := &Resource{
					TypeName: lifecycleTestTypeName(t),
					Schema:   schema,
					Read: func(context.Context, avngen.Client, ResourceData) error {
						reads++
						return nil
					},
					RefreshState: fastRefreshState(),
				}
				if tt.hasUpdate {
					r.Update = func(context.Context, avngen.Client, ResourceData) error {
						updates++
						return nil
					}
				}
				h := newTestHub(t, r)

				// The plan has no token: it's unknown until apply.
				d, err := r.NewData(
					WithState(map[string]any{
						"id":                     "foo",
						"token":                  "secret",
						"termination_protection": false,
						"timeouts":               map[string]any{"update": "20m"},
					}),
					WithPlan(map[string]any{
						"id":                     "foo",
						"termination_protection": tt.protection,
						"timeouts":               map[string]any{"update": "21m"},
					}),
				)
				require.NoError(t, err)

				rec := &checkpointRecorder{}
				changed, err := h.Update(t.Context(), r, d, rec.checkpoint(d))
				require.NoError(t, err)
				require.Equal(t, tt.reads > 0, changed)
				require.Equal(t, tt.updates, updates)
				require.Equal(t, tt.reads, reads)
				require.Equal(t, tt.reads, rec.calls, "saves only before a refresh")
			})
		}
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
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return avngen.Error{Status: http.StatusNotFound}
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				calls.Add(1)
				return nil
			},
			RefreshStateDisabled: true,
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

// A Create refused for a powered-off service claims nothing: it works once the service is on.
func TestCreatePoweredOffClaimsNothing(t *testing.T) {
	t.Parallel()

	creates := 0
	r := &Resource{
		TypeName:            lifecycleTestTypeName(t),
		IdentityFields:      []string{"project", "service_name", "name"},
		RequireServiceReady: []string{"pg"},
		AlreadyExists:       AlreadyExistsConflict,
		Read: func(context.Context, avngen.Client, ResourceData) error {
			return avngen.Error{Status: http.StatusNotFound}
		},
		Create: func(context.Context, avngen.Client, ResourceData) error {
			creates++
			return nil
		},
		RefreshStateDisabled: true,
	}
	completeTestResource(t, r)
	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceGet(mock.Anything, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypePoweroff, ServiceType: "pg"}, nil).
		Once()
	cache := &Cache{}
	h := New(client, cache)
	d := newFakeData(map[string]any{"project": "p", "service_name": "s", "name": "n"})

	err := h.Create(t.Context(), r, d, nil)
	var e *Error
	require.ErrorAs(t, err, &e)
	require.Equal(t, KindServicePoweredOff, e.Kind)
	require.Zero(t, creates)

	cache.StoreService("p", "s", &service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"})
	require.NoError(t, h.Create(t.Context(), r, d, nil))
	require.Equal(t, 1, creates)
}

func TestLifecycleDelete(t *testing.T) {
	t.Parallel()

	t.Run("Conflict releases keys after Delete", func(t *testing.T) {
		t.Parallel()

		typeName := lifecycleTestTypeName(t)
		exists := false
		r := &Resource{
			TypeName:       typeName,
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				if !exists {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				exists = true
				return nil
			},
			Delete: func(context.Context, avngen.Client, ResourceData) error {
				exists = false
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "item"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.ErrorIs(t, h.Create(t.Context(), r, d, nil), ErrConflict)

		require.NoError(t, h.Delete(t.Context(), r, d))
		require.NoError(t, h.Create(t.Context(), r, d, nil))
	})

	t.Run("Read of a gone resource releases keys", func(t *testing.T) {
		t.Parallel()

		exists := false
		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			RemoveMissing:  true,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				if !exists {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil
			},
			Create: func(context.Context, avngen.Client, ResourceData) error {
				exists = true
				return nil
			},
			RefreshState: fastRefreshState(),
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"project": "p", "name": "item"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		exists = false
		gone, err := h.Read(t.Context(), r, d)
		require.NoError(t, err)
		require.True(t, gone)
		require.NoError(t, h.Create(t.Context(), r, d, nil))
	})

	t.Run("without Delete releases keys", func(t *testing.T) {
		t.Parallel()

		r := &Resource{
			TypeName:       lifecycleTestTypeName(t),
			IdentityFields: []string{"name"},
			AlreadyExists:  AlreadyExistsConflict,
			Read: func(context.Context, avngen.Client, ResourceData) error {
				return avngen.Error{Status: http.StatusNotFound}
			},
			Create:               func(context.Context, avngen.Client, ResourceData) error { return nil },
			RefreshStateDisabled: true,
		}
		h := newTestHub(t, r)
		d := newFakeData(map[string]any{"name": "item"})

		require.NoError(t, h.Create(t.Context(), r, d, nil))
		require.NoError(t, h.Delete(t.Context(), r, d))
		require.NoError(t, h.Create(t.Context(), r, d, nil))
	})
}
