// Copyright (c) 2025 Aiven, Helsinki, Finland. https://aiven.io/

package terraform

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// timeoutsTestSchema returns a minimal schema for testing getTimeoutValue with NewResourceData.
func timeoutsTestSchema() *protocore.Schema {
	return &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id": {Type: protocore.SchemaTypeString},
			"timeouts": {
				Type: protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{
					"create":  {Type: protocore.SchemaTypeString},
					"read":    {Type: protocore.SchemaTypeString},
					"update":  {Type: protocore.SchemaTypeString},
					"delete":  {Type: protocore.SchemaTypeString},
					"default": {Type: protocore.SchemaTypeString},
				},
			},
		},
	}
}

func TestGetTimeoutValue(t *testing.T) {
	t.Parallel()

	const fallbackTimeout = 5 * time.Minute
	tests := []struct {
		name            string
		timeouts        map[string]any // create, read, update, delete, default
		timeoutType     timeoutType
		want            time.Duration
		wantErrorSubstr string // if non-empty, expect error containing this substring
	}{
		{
			name:        "valid create timeout",
			timeouts:    map[string]any{"create": "30s"},
			timeoutType: timeoutCreate,
			want:        30 * time.Second,
		},
		{
			name:        "valid read timeout",
			timeouts:    map[string]any{"read": "45s"},
			timeoutType: timeoutRead,
			want:        45 * time.Second,
		},
		{
			name:        "valid update timeout",
			timeouts:    map[string]any{"update": "1m"},
			timeoutType: timeoutUpdate,
			want:        1 * time.Minute,
		},
		{
			name:        "valid delete timeout",
			timeouts:    map[string]any{"delete": "2m"},
			timeoutType: timeoutDelete,
			want:        2 * time.Minute,
		},
		{
			name:        "valid default timeout",
			timeouts:    map[string]any{"default": "1m"},
			timeoutType: timeoutCreate,
			want:        1 * time.Minute,
		},
		{
			name:        "create falls back to default value",
			timeouts:    map[string]any{"default": "90s"},
			timeoutType: timeoutCreate,
			want:        90 * time.Second,
		},
		{
			name:            "invalid duration format",
			timeouts:        map[string]any{"create": "invalid"},
			timeoutType:     timeoutCreate,
			want:            0,
			wantErrorSubstr: "failed to parse timeout",
		},
		{
			name:        "uses default when timeout not specified",
			timeouts:    map[string]any{"update": "45s"},
			timeoutType: timeoutCreate,
			want:        fallbackTimeout,
		},
		{
			name:        "empty timeouts uses fallback",
			timeouts:    nil,
			timeoutType: timeoutCreate,
			want:        fallbackTimeout,
		},
		{
			name:        "complex duration format",
			timeouts:    map[string]any{"create": "1h2m3s"},
			timeoutType: timeoutCreate,
			want:        1*time.Hour + 2*time.Minute + 3*time.Second,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan := map[string]any{
				"id":       "test-id",
				"timeouts": tt.timeouts,
			}
			d, err := protocore.NewData(timeoutsTestSchema(), []string{"id"},
				protocore.WithPlan(plan),
			)
			require.NoError(t, err)

			got, err := getTimeoutValue(ctx, d, tt.timeoutType, fallbackTimeout)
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

// Plugin Framework timeout blocks don't expose the legacy SDKv2 `timeouts.default` field.
// The timeout resolver must only read that field when the current schema supports it.
func TestTimeoutWithDefault(t *testing.T) {
	t.Parallel()

	const fallbackTimeout = 5 * time.Minute

	t.Run("falls back when schema doesn't support default", func(t *testing.T) {
		schema := timeoutsTestSchema()
		delete(schema.Properties["timeouts"].Properties, string(timeoutDefault))

		plan := map[string]any{
			"id":       "test-id",
			"timeouts": map[string]any{"update": "45s"},
		}
		d, err := protocore.NewData(schema, []string{"id"}, protocore.WithPlan(plan))
		require.NoError(t, err)

		got, err := getTimeoutValue(t.Context(), d, timeoutCreate, fallbackTimeout)
		require.NoError(t, err)
		require.Equal(t, fallbackTimeout, got)
	})

	t.Run("uses default when schema supports it", func(t *testing.T) {
		plan := map[string]any{
			"id":       "test-id",
			"timeouts": map[string]any{"update": "45s", "default": "90s"},
		}
		d, err := protocore.NewData(timeoutsTestSchema(), []string{"id"}, protocore.WithPlan(plan))
		require.NoError(t, err)

		got, err := getTimeoutValue(t.Context(), d, timeoutCreate, fallbackTimeout)
		require.NoError(t, err)
		require.Equal(t, 90*time.Second, got)
	})
}
