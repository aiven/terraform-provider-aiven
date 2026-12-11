// Copyright (c) 2025 Aiven, Helsinki, Finland. https://aiven.io/

package protocore

import (
	"context"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"
)

// timeoutsTestSchema returns a minimal schema for testing timeoutOf.
func timeoutsTestSchema() *Schema {
	return &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id": {Type: SchemaTypeString},
			"timeouts": {
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"create":  {Type: SchemaTypeString},
					"read":    {Type: SchemaTypeString},
					"update":  {Type: SchemaTypeString},
					"delete":  {Type: SchemaTypeString},
					"default": {Type: SchemaTypeString},
				},
			},
		},
	}
}

func TestTimeoutOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		timeouts        map[string]any // create, read, update, delete, default
		op              Timeout
		want            time.Duration
		wantErrorSubstr string // if non-empty, expect error containing this substring
	}{
		{
			name:     "valid create timeout",
			timeouts: map[string]any{"create": "30s"},
			op:       TimeoutCreate,
			want:     30 * time.Second,
		},
		{
			name:     "valid read timeout",
			timeouts: map[string]any{"read": "45s"},
			op:       TimeoutRead,
			want:     45 * time.Second,
		},
		{
			name:     "valid update timeout",
			timeouts: map[string]any{"update": "1m"},
			op:       TimeoutUpdate,
			want:     1 * time.Minute,
		},
		{
			name:     "valid delete timeout",
			timeouts: map[string]any{"delete": "2m"},
			op:       TimeoutDelete,
			want:     2 * time.Minute,
		},
		{
			name:     "valid default timeout",
			timeouts: map[string]any{"default": "1m"},
			op:       TimeoutCreate,
			want:     1 * time.Minute,
		},
		{
			name:     "create falls back to default value",
			timeouts: map[string]any{"default": "90s"},
			op:       TimeoutCreate,
			want:     90 * time.Second,
		},
		{
			name:            "invalid duration format",
			timeouts:        map[string]any{"create": "invalid"},
			op:              TimeoutCreate,
			want:            0,
			wantErrorSubstr: "failed to parse timeout",
		},
		{
			name:     "uses default when timeout not specified",
			timeouts: map[string]any{"update": "45s"},
			op:       TimeoutCreate,
			want:     DefaultTimeout,
		},
		{
			name:     "empty timeouts uses DefaultTimeout",
			timeouts: nil,
			op:       TimeoutCreate,
			want:     DefaultTimeout,
		},
		{
			name:     "complex duration format",
			timeouts: map[string]any{"create": "1h2m3s"},
			op:       TimeoutCreate,
			want:     1*time.Hour + 2*time.Minute + 3*time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := map[string]any{
				"id":       "test-id",
				"timeouts": tt.timeouts,
			}
			d, err := NewData(timeoutsTestSchema(), []string{"id"}, WithPlan(plan))
			require.NoError(t, err)

			got, err := timeoutOf(d, tt.op)
			if tt.wantErrorSubstr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErrorSubstr)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// timeoutOf reads "timeouts.default" only when the schema has it.
func TestTimeoutWithDefault(t *testing.T) {
	t.Parallel()

	t.Run("falls back when schema doesn't support default", func(t *testing.T) {
		schema := timeoutsTestSchema()
		delete(schema.Properties["timeouts"].Properties, string(timeoutDefault))

		plan := map[string]any{
			"id":       "test-id",
			"timeouts": map[string]any{"update": "45s"},
		}
		d, err := NewData(schema, []string{"id"}, WithPlan(plan))
		require.NoError(t, err)

		got, err := timeoutOf(d, TimeoutCreate)
		require.NoError(t, err)
		require.Equal(t, DefaultTimeout, got)
	})

	t.Run("falls back when schema has no timeouts", func(t *testing.T) {
		schema := timeoutsTestSchema()
		delete(schema.Properties, "timeouts")

		d, err := NewData(schema, []string{"id"}, WithPlan(map[string]any{"id": "test-id"}))
		require.NoError(t, err)

		got, err := timeoutOf(d, TimeoutCreate)
		require.NoError(t, err)
		require.Equal(t, DefaultTimeout, got)
	})

	t.Run("fails on a non-string timeout", func(t *testing.T) {
		schema := timeoutsTestSchema()
		schema.Properties["timeouts"].Properties["create"] = &Schema{Type: SchemaTypeInt}

		plan := map[string]any{
			"id":       "test-id",
			"timeouts": map[string]any{"create": 30},
		}
		d, err := NewData(schema, []string{"id"}, WithPlan(plan))
		require.NoError(t, err)

		_, err = timeoutOf(d, TimeoutCreate)
		require.ErrorContains(t, err, `timeout value for "create" must be a duration string`)
	})

	t.Run("uses default when schema supports it", func(t *testing.T) {
		plan := map[string]any{
			"id":       "test-id",
			"timeouts": map[string]any{"update": "45s", "default": "90s"},
		}
		d, err := NewData(timeoutsTestSchema(), []string{"id"}, WithPlan(plan))
		require.NoError(t, err)

		got, err := timeoutOf(d, TimeoutCreate)
		require.NoError(t, err)
		require.Equal(t, 90*time.Second, got)
	})
}

func TestLifecycleTimeouts(t *testing.T) {
	t.Parallel()

	timeoutsData := func(t *testing.T, timeouts map[string]any) *Data {
		plan := map[string]any{"id": "test-id", "timeouts": timeouts}
		d, err := NewData(timeoutsTestSchema(), []string{"id"}, WithPlan(plan))
		require.NoError(t, err)
		return d
	}

	deadlineIn := func(t *testing.T, want time.Duration) View {
		return func(ctx context.Context, _ avngen.Client, _ ResourceData) error {
			deadline, ok := ctx.Deadline()
			require.True(t, ok)
			require.WithinDuration(t, time.Now().Add(want), deadline, 5*time.Second)
			return nil
		}
	}

	t.Run("each operation runs within its timeout", func(t *testing.T) {
		t.Parallel()
		r := &Resource{
			TypeName:             lifecycleTestTypeName(t),
			Create:               deadlineIn(t, time.Minute),
			Read:                 deadlineIn(t, 2*time.Minute),
			Update:               deadlineIn(t, 3*time.Minute),
			Delete:               deadlineIn(t, 4*time.Minute),
			RefreshStateDisabled: true,
		}
		h := newTestHub(t, r)
		d := timeoutsData(t, map[string]any{
			"create": "1m",
			"read":   "2m",
			"update": "3m",
			"delete": "4m",
		})
		require.NoError(t, h.Create(t.Context(), r, d, nil))
		_, err := h.Read(t.Context(), r, d)
		require.NoError(t, err)
		changed, err := h.Update(t.Context(), r, d, nil)
		require.NoError(t, err)
		require.True(t, changed)
		require.NoError(t, h.Delete(t.Context(), r, d))
	})

	t.Run("without a timeout, DefaultTimeout applies", func(t *testing.T) {
		t.Parallel()
		r := &Resource{TypeName: lifecycleTestTypeName(t), Read: deadlineIn(t, DefaultTimeout)}
		h := newTestHub(t, r)
		_, err := h.Read(t.Context(), r, timeoutsData(t, nil))
		require.NoError(t, err)
	})

	t.Run("an invalid timeout fails before the operation", func(t *testing.T) {
		t.Parallel()
		called := false
		r := &Resource{
			TypeName: lifecycleTestTypeName(t),
			Read:     func(context.Context, avngen.Client, ResourceData) error { return nil },
			Create: func(context.Context, avngen.Client, ResourceData) error {
				called = true
				return nil
			},
		}
		h := newTestHub(t, r)
		d := timeoutsData(t, map[string]any{"create": "soon"})
		require.ErrorContains(t, h.Create(t.Context(), r, d, nil), `failed to parse timeout value for "create"`)
		require.False(t, called)
	})
}
