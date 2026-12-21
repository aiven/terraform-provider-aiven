// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package modifiers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestUserConfigDocRowsModifiers(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema()

	t.Run("O10: dotted API name is sent on expand", func(t *testing.T) {
		t.Parallel()
		block := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"pg_stat_statements__dot__track": {
					Type:     protocore.SchemaTypeString,
					JSONName: "pg_stat_statements.track",
				},
			},
		}
		got := expandOptions(block, map[string]any{"pg_stat_statements__dot__track": "all"}, false)
		require.Equal(t, map[string]any{"pg_stat_statements.track": "all"}, got)
	})

	t.Run("O9: create-only user config option is dropped on update", func(t *testing.T) {
		t.Parallel()
		block := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"server":         {Type: protocore.SchemaTypeString},
				"admin_password": {Type: protocore.SchemaTypeString, CreateOnly: true},
			},
		}
		got := expandOptions(block, map[string]any{
			"server":         "x",
			"admin_password": "secret",
		}, false)
		require.Equal(t, map[string]any{"server": "x"}, got)
	})

	t.Run("C1: create sends create-only user config options", func(t *testing.T) {
		t.Parallel()
		block := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"server":         {Type: protocore.SchemaTypeString},
				"admin_password": {Type: protocore.SchemaTypeString, CreateOnly: true},
			},
		}
		got := expandOptions(block, map[string]any{
			"server":         "x",
			"admin_password": "secret",
		}, true)
		require.Equal(t, map[string]any{"server": "x", "admin_password": "secret"}, got)
	})

	t.Run("F4: switching ip_filter shape sends only the new option", func(t *testing.T) {
		t.Parallel()
		inner := sch.Properties["rsyslog_user_config"].Items
		got := protocore.KeepConfigured(inner,
			map[string]any{"ip_filter": []any{}, "ip_filter_string": []any{"10.0.0.0/8"}},
			map[string]any{"ip_filter_string": []any{"10.0.0.0/8"}},
			map[string]any{"ip_filter": []any{"10.0.0.0/8"}},
		)
		require.Equal(t, map[string]any{"ip_filter_string": []any{"10.0.0.0/8"}}, got)
	})

	t.Run("N2: empty nested block is omitted from the API payload", func(t *testing.T) {
		t.Parallel()
		d, err := protocore.NewData(sch, nil)
		require.NoError(t, err)
		dto := map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": map[string]any{"site": "datadoghq.com", "opensearch": map[string]any{}},
		}
		require.NoError(t, ExpandUserConfig("endpoint_type")(d, dto))
		require.Equal(t, map[string]any{"site": "datadoghq.com"}, dto["user_config"])
	})

	t.Run("B1: removed tables block sends nothing when unchanged", func(t *testing.T) {
		t.Parallel()
		plan := map[string]any{
			"id": "my-endpoint", "endpoint_type": "datadog",
			"datadog_user_config": []any{map[string]any{"site": "datadoghq.com"}},
		}
		state := map[string]any{
			"id": "my-endpoint", "endpoint_type": "datadog",
			"datadog_user_config": []any{map[string]any{
				"site":   "datadoghq.com",
				"tables": []any{map[string]any{"name": "foo"}},
			}},
		}
		d, err := protocore.NewData(sch, nil,
			protocore.WithPlan(plan),
			protocore.WithState(state),
			withTestConfig(plan),
		)
		require.NoError(t, err)
		var req struct {
			UserConfig map[string]any `json:"user_config"`
		}
		require.ErrorIs(t, d.Expand(&req, ExpandUserConfig("endpoint_type")), protocore.ErrNoChanges)
	})

	t.Run("O3: an update for another option doesn't send a removed one", func(t *testing.T) {
		t.Parallel()
		data := func(options map[string]any) map[string]any {
			return map[string]any{"id": "my-endpoint", "endpoint_type": "datadog", "datadog_user_config": []any{options}}
		}
		d, err := protocore.NewData(sch, nil,
			protocore.WithPlan(data(map[string]any{"site": "datadoghq.eu", "datadog_tags": []any{"a"}})),
			protocore.WithState(data(map[string]any{"site": "datadoghq.com", "datadog_tags": []any{"a"}})),
			withTestConfig(data(map[string]any{"site": "datadoghq.eu"})),
		)
		require.NoError(t, err)
		var req struct {
			UserConfig map[string]any `json:"user_config"`
		}
		require.NoError(t, d.Expand(&req, ExpandUserConfig("endpoint_type")))
		require.Equal(t, map[string]any{"site": "datadoghq.eu"}, req.UserConfig)
	})
}
