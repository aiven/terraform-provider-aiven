// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserConfigDocRowsOptionsAndLists(t *testing.T) {
	t.Parallel()

	uc := userConfigTestSchema().Properties["rsyslog_user_config"]
	inner := uc.Items
	networks := []any{"10.0.0.0/8"}

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":              {Type: SchemaTypeString, Computed: true},
			"foo_user_config": uc,
		},
	}
	t.Run("O1: defined option is sent", func(t *testing.T) {
		t.Parallel()
		got := KeepConfigured(inner, map[string]any{"server": "y"}, map[string]any{"server": "y"}, map[string]any{})
		require.Equal(t, map[string]any{"server": "y"}, got)
	})

	t.Run("O4: configured option changed outside Terraform is sent", func(t *testing.T) {
		t.Parallel()
		planBlock := map[string]any{"server": "a"}
		stateBlock := map[string]any{"server": "b"}
		rd, err := NewData(sch, []string{"id"},
			WithPlan(map[string]any{"id": "1", "foo_user_config": []any{planBlock}}),
			WithState(map[string]any{"id": "1", "foo_user_config": []any{stateBlock}}),
			withTestRawConfig(map[string]any{
				"id":              "1",
				"foo_user_config": []any{planBlock},
			}),
		)
		require.NoError(t, err)
		require.Equal(t, []string{"server"}, rd.UserConfigChanges("foo_user_config"))
		got := KeepConfigured(inner, planBlock, planBlock, stateBlock)
		require.Equal(t, map[string]any{"server": "a"}, got)
	})

	t.Run("O12: option changed under ignore_changes is not a change", func(t *testing.T) {
		t.Parallel()
		data := func(server string, filter []any) map[string]any {
			return map[string]any{"id": "1", "foo_user_config": []any{map[string]any{"server": server, "ip_filter": filter}}}
		}

		rd, err := NewData(sch, []string{"id"},
			WithPlan(data("x", networks)),
			WithState(data("x", networks)),
			withTestRawConfig(data("y", networks)),
		)
		require.NoError(t, err)
		err = rd.Expand(map[string]any{}, func(ResourceData, map[string]any) error { return nil })
		require.ErrorIs(t, err, ErrNoChanges)

		filter := []any{"0.0.0.0/0"}
		rd, err = NewData(sch, []string{"id"},
			WithPlan(data("x", filter)),
			WithState(data("x", networks)),
			withTestRawConfig(data("y", filter)),
		)
		require.NoError(t, err)
		var sent map[string]any
		require.NoError(t, rd.Expand(&sent))
		require.Equal(t, map[string]any{"server": "x", "ip_filter": filter}, sent["foo_user_config"])
	})

	t.Run("N1: removed nested block is not sent", func(t *testing.T) {
		t.Parallel()
		datadog := userConfigTestSchema().Properties["datadog_user_config"].Items
		got := KeepConfigured(datadog,
			map[string]any{"site": "x", "opensearch": []any{}},
			map[string]any{"site": "x"},
			map[string]any{"site": "x", "opensearch": []any{map[string]any{"index_stats_enabled": true}}},
		)
		require.Equal(t, map[string]any{"site": "x"}, got)
	})

	t.Run("N3: nested block configured options are sent", func(t *testing.T) {
		t.Parallel()
		datadog := userConfigTestSchema().Properties["datadog_user_config"].Items
		got := KeepConfigured(datadog,
			map[string]any{"site": "x", "opensearch": map[string]any{"index_stats_enabled": true}},
			map[string]any{"site": "x", "opensearch": map[string]any{"index_stats_enabled": true}},
			map[string]any{"site": "x"},
		)
		require.Equal(t, map[string]any{
			"site":       "x",
			"opensearch": map[string]any{"index_stats_enabled": true},
		}, got)
	})

	t.Run("C2: import plans configured options as added", func(t *testing.T) {
		t.Parallel()
		configBlock := map[string]any{"server": "x", "ip_filter": networks}
		rd, err := NewData(sch, []string{"id"},
			WithPlan(map[string]any{"id": "1", "foo_user_config": []any{configBlock}}),
			WithState(map[string]any{"id": "1"}),
			withTestRawConfig(map[string]any{
				"id":              "1",
				"foo_user_config": []any{configBlock},
			}),
		)
		require.NoError(t, err)
		require.ElementsMatch(t, []string{"server", "ip_filter"}, rd.UserConfigChanges("foo_user_config"))
	})

	t.Run("I3: sent list item keeps zero stored for an unset field", func(t *testing.T) {
		t.Parallel()
		rules := &Schema{
			Type: SchemaTypeList,
			Items: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"name":    {Type: SchemaTypeString, Required: true},
					"port":    {Type: SchemaTypeInt, Default: 8080},
					"enabled": {Type: SchemaTypeBool},
				},
			},
		}
		block := &Schema{
			Type:       SchemaTypeObject,
			Properties: map[string]*Schema{"rules": rules},
		}
		plan := map[string]any{"rules": []any{map[string]any{"name": "a", "port": 0, "enabled": false}}}
		config := map[string]any{"rules": []any{map[string]any{"name": "a", "enabled": false}}}
		state := map[string]any{"rules": []any{map[string]any{"name": "a", "port": 0, "enabled": true}}}
		got := KeepConfigured(block, plan, config, state)
		require.Equal(t, []any{map[string]any{"name": "a", "port": 0, "enabled": false}}, got["rules"])
	})

	t.Run("I12: configured list item field changed outside Terraform is a change", func(t *testing.T) {
		t.Parallel()
		datadogUC := userConfigTestSchema().Properties["datadog_user_config"]
		dSch := &Schema{
			Type: SchemaTypeObject,
			Properties: map[string]*Schema{
				"id":                  {Type: SchemaTypeString, Computed: true},
				"datadog_user_config": datadogUC,
			},
		}
		configTable := map[string]any{
			"name":              "metrics",
			"auto_offset_reset": "earliest",
		}
		stateTable := map[string]any{
			"name":              "metrics",
			"auto_offset_reset": "latest",
		}
		rd, err := NewData(dSch, []string{"id"},
			WithPlan(map[string]any{"id": "1", "datadog_user_config": []any{map[string]any{
				"tables": []any{configTable},
			}}}),
			WithState(map[string]any{"id": "1", "datadog_user_config": []any{map[string]any{
				"tables": []any{stateTable},
			}}}),
			withTestRawConfig(map[string]any{
				"id": "1",
				"datadog_user_config": []any{map[string]any{
					"tables": []any{configTable},
				}},
			}),
		)
		require.NoError(t, err)
		require.Equal(t, []string{"tables"}, rd.UserConfigChanges("datadog_user_config"))
	})

	t.Run("an item added or removed outside Terraform is a change, the update sends the configured list", func(t *testing.T) {
		t.Parallel()
		datadogUC := userConfigTestSchema().Properties["datadog_user_config"]
		dSch := &Schema{
			Type: SchemaTypeObject,
			Properties: map[string]*Schema{
				"id":                  {Type: SchemaTypeString, Computed: true},
				"datadog_user_config": datadogUC,
			},
		}
		foo, bar := map[string]any{"name": "foo"}, map[string]any{"name": "bar"}
		data := func(tables ...any) map[string]any {
			return map[string]any{"id": "1", "datadog_user_config": []any{map[string]any{"tables": tables}}}
		}
		for _, tc := range []struct {
			name          string
			config, state []any
		}{
			{name: "I15: added outside Terraform", config: []any{foo}, state: []any{foo, bar}},
			{name: "I16: removed outside Terraform", config: []any{foo, bar}, state: []any{foo}},
			{name: "I1: an empty item added", config: []any{map[string]any{}, map[string]any{}}, state: []any{map[string]any{}}},
			{name: "I15: added outside Terraform, only empty items configured", config: []any{map[string]any{}}, state: []any{map[string]any{}, foo}},
		} {
			rd, err := NewData(dSch, []string{"id"},
				WithPlan(data(tc.config...)),
				WithState(data(tc.state...)),
				withTestRawConfig(data(tc.config...)),
			)
			require.NoError(t, err, tc.name)
			require.Equal(t, []string{"tables"}, rd.UserConfigChanges("datadog_user_config"), tc.name)
			got := KeepConfigured(datadogUC.Items,
				map[string]any{"tables": tc.config},
				map[string]any{"tables": tc.config},
				map[string]any{"tables": tc.state},
			)
			require.Equal(t, map[string]any{"tables": tc.config}, got, tc.name)
		}
	})
}
