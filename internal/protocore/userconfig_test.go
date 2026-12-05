// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package protocore

import (
	"cmp"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKeepConfigured(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema().Properties["rsyslog_user_config"].Items
	datadog := userConfigTestSchema().Properties["datadog_user_config"].Items
	networks := []any{"10.0.0.0/8"}
	objects := []any{map[string]any{"network": "10.0.0.0/8"}}
	tables := []any{map[string]any{"name": "foo"}}

	cases := []struct {
		name                string
		sch                 *Schema
		plan, config, state map[string]any
		want                map[string]any
	}{
		{
			name:   "removed list of blocks isn't sent alongside another change",
			sch:    datadog,
			plan:   map[string]any{"site": "bar", "tables": []any{}},
			config: map[string]any{"site": "bar", "tables": []any{}},
			state:  map[string]any{"site": "foo", "tables": tables},
			want:   map[string]any{"site": "bar"},
		},
		{
			name:   "configured list of blocks is sent",
			sch:    datadog,
			plan:   map[string]any{"tables": tables},
			config: map[string]any{"tables": tables},
			state:  map[string]any{},
			want:   map[string]any{"tables": tables},
		},
		{
			name:   "removed option isn't sent",
			plan:   map[string]any{"server": "foo", "ip_filter": networks},
			config: map[string]any{},
			state:  map[string]any{"server": "foo", "ip_filter": networks},
			want:   map[string]any{},
		},
		{
			name:   "cleared ip_filter is sent",
			plan:   map[string]any{"ip_filter": []any{}},
			config: map[string]any{},
			state:  map[string]any{"ip_filter": networks},
			want:   map[string]any{"ip_filter": []any{}},
		},
		{
			name:   "ip_filter replaced with ip_filter_string isn't sent",
			plan:   map[string]any{"ip_filter": []any{}, "ip_filter_string": networks},
			config: map[string]any{"ip_filter_string": networks},
			state:  map[string]any{"ip_filter": networks},
			want:   map[string]any{"ip_filter_string": networks},
		},
		{
			name:   "removed ip_filter_object is sent",
			plan:   map[string]any{"ip_filter_object": []any{}},
			config: map[string]any{"ip_filter_object": []any{}},
			state:  map[string]any{"ip_filter_object": objects},
			want:   map[string]any{"ip_filter_object": []any{}},
		},
		{
			name: "configured ip_filter_object sends description",
			plan: map[string]any{
				"ip_filter_object": []any{map[string]any{
					"network": "10.0.0.0/8", "description": "office",
				}},
			},
			config: map[string]any{
				"ip_filter_object": []any{map[string]any{
					"network": "10.0.0.0/8", "description": "office",
				}},
			},
			state: map[string]any{"ip_filter_string": networks},
			want: map[string]any{
				"ip_filter_object": []any{map[string]any{
					"network": "10.0.0.0/8", "description": "office",
				}},
			},
		},
		{
			name:   "ip_filter_object replaced with ip_filter_string isn't sent",
			plan:   map[string]any{"ip_filter_object": []any{}, "ip_filter_string": networks},
			config: map[string]any{"ip_filter_object": []any{}, "ip_filter_string": networks},
			state:  map[string]any{"ip_filter_object": objects},
			want:   map[string]any{"ip_filter_string": networks},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := maps.Clone(tc.plan)
			assert.Equal(t, tc.want, KeepConfigured(cmp.Or(tc.sch, sch), tc.plan, tc.config, tc.state))
			assert.Equal(t, plan, tc.plan)
		})
	}
}

func userConfigTestSchema() *Schema {
	object := func(props map[string]*Schema) *Schema {
		return &Schema{Type: SchemaTypeList, IsObject: true, Computed: true, Items: &Schema{Type: SchemaTypeObject, Properties: props}}
	}
	userConfig := func(props map[string]*Schema) *Schema {
		s := object(props)
		s.IsUserConfig = true
		return s
	}
	return &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":            {Type: SchemaTypeString, Computed: true},
			"endpoint_type": {Type: SchemaTypeString},
			"datadog_user_config": userConfig(map[string]*Schema{
				"site":            {Type: SchemaTypeString, Computed: true},
				"max_jmx_metrics": {Type: SchemaTypeInt, Computed: true},
				"datadog_tags":    {Type: SchemaTypeList, Computed: true, Items: &Schema{Type: SchemaTypeString}},
				"tables": {Type: SchemaTypeList, Computed: true, Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"name":              {Type: SchemaTypeString, Computed: true},
						"auto_offset_reset": {Type: SchemaTypeString, Computed: true},
						"settings": object(map[string]*Schema{
							"max_block_size": {Type: SchemaTypeInt, Computed: true},
						}),
						"topics": {Type: SchemaTypeList, Computed: true, Items: &Schema{
							Type: SchemaTypeObject,
							Properties: map[string]*Schema{
								"name":      {Type: SchemaTypeString, Computed: true},
								"partition": {Type: SchemaTypeInt, Computed: true},
							},
						}},
					},
				}},
				"opensearch": object(map[string]*Schema{
					"index_stats_enabled":  {Type: SchemaTypeBool, Computed: true},
					"pshard_stats_enabled": {Type: SchemaTypeBool, Computed: true},
				}),
			}),
			"rsyslog_user_config": userConfig(map[string]*Schema{
				"server":           {Type: SchemaTypeString, Computed: true},
				"ip_filter":        {Type: SchemaTypeSet, Computed: true, Items: &Schema{Type: SchemaTypeString}},
				"ip_filter_string": {Type: SchemaTypeSet, Computed: true, JSONName: "ip_filter", Items: &Schema{Type: SchemaTypeString}},
				"ip_filter_object": {Type: SchemaTypeSet, Computed: true, JSONName: "ip_filter", Items: &Schema{
					Type:       SchemaTypeObject,
					Properties: map[string]*Schema{"network": {Type: SchemaTypeString}, "description": {Type: SchemaTypeString}},
				}},
			}),
		},
	}
}
