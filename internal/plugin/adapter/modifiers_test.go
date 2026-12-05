// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package adapter

import (
	"cmp"
	"maps"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetFixedValues(t *testing.T) {
	t.Parallel()

	t.Run("sets and overrides fields", func(t *testing.T) {
		dto := map[string]any{"cloud_provider": "aws", "display_name": "foo"}
		err := SetFixedValues(map[string]string{
			"cloud_provider":   "azure",
			"deployment_model": "standard",
		})(nil, dto)
		require.NoError(t, err)
		require.Equal(t, map[string]any{
			"cloud_provider":   "azure",
			"deployment_model": "standard",
			"display_name":     "foo",
		}, dto)
	})
}

func TestExpandUserConfig(t *testing.T) {
	t.Parallel()

	mod := ExpandUserConfig("endpoint_type")
	d, err := NewResourceData(userConfigTestSchema(), nil)
	require.NoError(t, err)

	t.Run("selected block becomes user_config", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": map[string]any{"site": "datadoghq.com"},
			"rsyslog_user_config": map[string]any{"server": "syslog.example.com"},
			"display_name":        "foo",
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{"site": "datadoghq.com"}, dto["user_config"])
		assert.NotContains(t, dto, "datadog_user_config")
		assert.NotContains(t, dto, "rsyslog_user_config")
		assert.Equal(t, "foo", dto["display_name"])
	})

	t.Run("missing selected block sends empty map", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type":       "datadog",
			"rsyslog_user_config": map[string]any{"server": "syslog.example.com"},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{}, dto["user_config"])
	})

	t.Run("empty slice block sends empty map", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{}, dto["user_config"])
	})

	t.Run("unset nested objects are not sent", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type": "datadog",
			"datadog_user_config": map[string]any{
				"site":       "datadoghq.com",
				"opensearch": []any{},
				"tables": []any{
					map[string]any{"name": "foo", "settings": []any{}, "topics": []any{}},
					map[string]any{"name": "bar", "settings": map[string]any{"max_block_size": 1}},
				},
			},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{
			"site": "datadoghq.com",
			"tables": []any{
				map[string]any{"name": "foo", "topics": []any{}},
				map[string]any{"name": "bar", "settings": map[string]any{"max_block_size": 1}},
			},
		}, dto["user_config"])
	})
}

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
			assert.Equal(t, tc.want, keepConfigured(cmp.Or(tc.sch, sch), tc.plan, tc.config, tc.state))
			assert.Equal(t, plan, tc.plan)
		})
	}
}

func TestValidateUserConfig(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema()
	sch.Properties["external_postgresql"] = userConfigTestSchema().Properties["rsyslog_user_config"]
	validate := ValidateUserConfig("endpoint_type")
	block := []any{map[string]any{"server": "syslog.example.com"}}

	cases := []struct {
		name   string
		config map[string]any
		err    string
	}{
		{
			name:   "selected block",
			config: map[string]any{"endpoint_type": "rsyslog", "rsyslog_user_config": block, "datadog_user_config": []any{}},
		},
		{
			name:   "block of another type",
			config: map[string]any{"endpoint_type": "datadog", "rsyslog_user_config": block},
			err:    `rsyslog_user_config can't be set when endpoint_type is "datadog"`,
		},
		{
			name:   "legacy block",
			config: map[string]any{"endpoint_type": "external_postgresql", "external_postgresql": block},
		},
		{
			name:   "legacy block of another type",
			config: map[string]any{"endpoint_type": "datadog", "external_postgresql": block},
			err:    `external_postgresql can't be set when endpoint_type is "datadog"`,
		},
		{
			name:   "unknown type",
			config: map[string]any{"rsyslog_user_config": block},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, err := NewResourceData(sch, nil, WithTestPlan(tc.config))
			require.NoError(t, err)
			err = validate(t.Context(), nil, d)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.err)
		})
	}
}

func TestRequireUserConfig(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema()
	modifier := RequireUserConfig("endpoint_type", "rsyslog")
	block := []any{map[string]any{"server": "syslog.example.com"}}

	blockSch := sch.Properties["rsyslog_user_config"]
	unknownBlock, err := toTFValue(blockSch, nil)
	require.NoError(t, err)
	unknownPlan := tftypes.NewValue(unknownBlock.Type(), tftypes.UnknownValue)

	cases := []struct {
		name string
		plan map[string]any
		err  string
	}{
		{
			name: "create without block",
			plan: map[string]any{"endpoint_type": "rsyslog"},
			err:  `rsyslog_user_config is required when endpoint_type is "rsyslog"`,
		},
		{
			name: "create with block",
			plan: map[string]any{"endpoint_type": "rsyslog", "rsyslog_user_config": block},
		},
		{
			name: "create with unknown block",
			plan: map[string]any{"endpoint_type": "rsyslog", "rsyslog_user_config": unknownPlan},
		},
		{
			name: "update without block",
			plan: map[string]any{"id": "project/endpoint-id", "endpoint_type": "rsyslog"},
		},
		{
			name: "type not in kinds without block",
			plan: map[string]any{"endpoint_type": "datadog"},
		},
		{
			name: "no discriminator in plan",
			plan: map[string]any{"rsyslog_user_config": block},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, err := NewResourceData(sch, nil, WithTestPlan(tc.plan))
			require.NoError(t, err)
			err = modifier(t.Context(), nil, d)
			if tc.err == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tc.err)
		})
	}
}

// An update without the block keeps the API settings: an empty user config would remove secrets,
// e.g., the Datadog API key.
func TestExpandUserConfigWithoutChanges(t *testing.T) {
	t.Parallel()

	block := []any{map[string]any{"server": "syslog.example.com"}}
	cases := []struct {
		name    string
		plan    map[string]any
		state   map[string]any
		changed bool
	}{
		{name: "same block", plan: map[string]any{"rsyslog_user_config": block}},
		{name: "changed block", plan: map[string]any{"rsyslog_user_config": []any{map[string]any{"server": "other.example.com"}}}, changed: true},
		{name: "empty block", plan: map[string]any{"rsyslog_user_config": []any{map[string]any{}}}},
		{name: "removed block", plan: map[string]any{}},
		{name: "new block", plan: map[string]any{"rsyslog_user_config": block}, state: map[string]any{}, changed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.state == nil {
				tc.state = map[string]any{"rsyslog_user_config": block}
			}
			for _, m := range []map[string]any{tc.plan, tc.state} {
				m["id"] = "my-endpoint"
				m["endpoint_type"] = "rsyslog"
			}
			d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(tc.plan), WithTestState(tc.state), WithTestConfig(tc.plan))
			require.NoError(t, err)

			var req struct {
				UserConfig map[string]any `json:"user_config"`
			}
			err = d.Expand(&req, ExpandUserConfig("endpoint_type"))
			if tc.changed {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrNoChanges)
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

func TestFlattenUserConfig(t *testing.T) {
	t.Parallel()

	mod := FlattenUserConfig("endpoint_type")
	dataSource, err := NewResourceData(userConfigTestSchema(), nil, WithIsDataSource())
	require.NoError(t, err)

	// The API returns the defaults too
	response := func() map[string]any {
		return map[string]any{
			"endpoint_type": "datadog",
			"user_config": map[string]any{
				"site":            "datadoghq.com",
				"max_jmx_metrics": 2000,
				"datadog_tags":    []any{"a", "b"},
				"opensearch":      map[string]any{"index_stats_enabled": true, "pshard_stats_enabled": false},
			},
		}
	}

	t.Run("data source keeps all options", func(t *testing.T) {
		t.Parallel()
		dto := response()
		want := dto["user_config"]
		require.NoError(t, mod(dataSource, dto))
		require.Equal(t, want, dto["datadog_user_config"])
		assert.NotContains(t, dto, "user_config")
	})

	t.Run("data source sets no block for empty user_config", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type": "datadog",
			"user_config":   map[string]any{},
		}
		require.NoError(t, mod(dataSource, dto))
		assert.NotContains(t, dto, "user_config")
		assert.NotContains(t, dto, "datadog_user_config")
	})

	t.Run("data source sets no block for nil user_config", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{"endpoint_type": "datadog"}
		require.NoError(t, mod(dataSource, dto))
		assert.NotContains(t, dto, "datadog_user_config")
	})

	t.Run("resource drops default ip_filter", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type":       "rsyslog",
			"rsyslog_user_config": []any{map[string]any{"server": "syslog.example.com"}},
		}))
		require.NoError(t, err)

		dto := map[string]any{
			"endpoint_type": "rsyslog",
			"user_config": map[string]any{
				"server":    "syslog.example.com",
				"ip_filter": []any{"0.0.0.0/0", "::/0"},
			},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{"server": "syslog.example.com"}, dto["rsyslog_user_config"])
	})

	t.Run("data source fills each ip_filter option", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type": "rsyslog",
			"user_config":   map[string]any{"ip_filter": []any{map[string]any{"network": "10.0.0.0/8", "description": "office"}}},
		}
		require.NoError(t, mod(dataSource, dto))
		require.Equal(t, map[string]any{
			"ip_filter":        []any{"10.0.0.0/8"},
			"ip_filter_string": []any{"10.0.0.0/8"},
			"ip_filter_object": []any{map[string]any{"network": "10.0.0.0/8", "description": "office"}},
		}, dto["rsyslog_user_config"])
	})

	t.Run("unknown kind sets no block", func(t *testing.T) {
		t.Parallel()
		dto := map[string]any{
			"endpoint_type": "unknown",
			"user_config":   map[string]any{"site": "x"},
		}
		require.NoError(t, mod(dataSource, dto))
		assert.NotContains(t, dto, "user_config")
		assert.NotContains(t, dto, "datadog_user_config")
		assert.NotContains(t, dto, "rsyslog_user_config")
	})

	t.Run("resource keeps options set in the plan", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type": "datadog",
			"datadog_user_config": []any{map[string]any{
				"site":         "datadoghq.com",
				"datadog_tags": []any{"a"},
				"opensearch":   []any{map[string]any{"index_stats_enabled": true}},
			}},
		}))
		require.NoError(t, err)

		dto := response()
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{
			"site":         "datadoghq.com",
			"datadog_tags": []any{"a", "b"},
			"opensearch":   map[string]any{"index_stats_enabled": true},
		}, dto["datadog_user_config"])
	})

	t.Run("resource keeps options set in the state on read", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestState(map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{map[string]any{"max_jmx_metrics": 1000}},
		}))
		require.NoError(t, err)

		dto := response()
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{"max_jmx_metrics": 2000}, dto["datadog_user_config"])
	})

	t.Run("resource sets no block when it is not set", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{},
		}))
		require.NoError(t, err)

		dto := response()
		require.NoError(t, mod(d, dto))
		assert.NotContains(t, dto, "datadog_user_config")
		assert.NotContains(t, dto, "user_config")
	})

	t.Run("resource keeps an empty block", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{map[string]any{}},
		}))
		require.NoError(t, err)

		dto := map[string]any{"endpoint_type": "datadog", "user_config": map[string]any{}}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{}, dto["datadog_user_config"])
	})

	t.Run("resource keeps the options set in each list object", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type": "datadog",
			"datadog_user_config": []any{map[string]any{
				"tables": []any{
					map[string]any{"name": "foo", "topics": []any{map[string]any{"name": "foo"}}},
					map[string]any{"name": "bar", "auto_offset_reset": "latest"},
				},
			}},
		}))
		require.NoError(t, err)

		dto := map[string]any{
			"endpoint_type": "datadog",
			"user_config": map[string]any{
				"site": "datadoghq.com",
				"tables": []any{
					map[string]any{
						"name":              "foo",
						"auto_offset_reset": "earliest",
						"topics":            []any{map[string]any{"name": "foo", "partition": 0}},
					},
					map[string]any{"name": "bar", "auto_offset_reset": "latest"},
				},
			},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{
			"tables": []any{
				map[string]any{"name": "foo", "topics": []any{map[string]any{"name": "foo"}}},
				map[string]any{"name": "bar", "auto_offset_reset": "latest"},
			},
		}, dto["datadog_user_config"])
	})

	t.Run("resource drops the default list objects", func(t *testing.T) {
		t.Parallel()
		// A list block without blocks is planned as an empty list, not null
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{map[string]any{"site": "datadoghq.com", "tables": []any{}}},
		}))
		require.NoError(t, err)

		dto := map[string]any{
			"endpoint_type": "datadog",
			"user_config": map[string]any{
				"site":   "datadoghq.com",
				"tables": []any{map[string]any{"name": "default", "auto_offset_reset": "earliest"}},
			},
		}
		require.NoError(t, mod(d, dto))
		require.Equal(t, map[string]any{"site": "datadoghq.com", "tables": []any{}}, dto["datadog_user_config"])
	})

	t.Run("resource state mirrors the plan", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(map[string]any{
			"endpoint_type":       "datadog",
			"datadog_user_config": []any{map[string]any{"site": "datadoghq.com"}},
		}))
		require.NoError(t, err)

		require.NoError(t, d.Flatten(response(), mod))
		assert.Equal(t, []any{map[string]any{"site": "datadoghq.com"}}, d.Get("datadog_user_config"))
		_, ok := d.GetOk("rsyslog_user_config")
		assert.False(t, ok)
	})
}

func TestLegacyUserConfig(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema()
	sch.Properties["external_postgresql"] = userConfigTestSchema().Properties["rsyslog_user_config"]

	t.Run("expand sends the legacy block", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(sch, nil, WithTestPlan(map[string]any{}))
		require.NoError(t, err)
		dto := map[string]any{
			"endpoint_type":       "external_postgresql",
			"external_postgresql": map[string]any{"server": "pg.example.com"},
			"datadog_user_config": map[string]any{"site": "datadoghq.com"},
		}
		require.NoError(t, ExpandUserConfig("endpoint_type")(d, dto))
		assert.Equal(t, map[string]any{
			"endpoint_type": "external_postgresql",
			"user_config":   map[string]any{"server": "pg.example.com"},
		}, dto)
	})

	t.Run("flatten sets the legacy block", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(sch, nil, WithIsDataSource())
		require.NoError(t, err)
		dto := map[string]any{"endpoint_type": "external_postgresql", "user_config": map[string]any{"server": "pg.example.com"}}
		require.NoError(t, FlattenUserConfig("endpoint_type")(d, dto))
		assert.Equal(t, map[string]any{"endpoint_type": "external_postgresql", "external_postgresql": map[string]any{"server": "pg.example.com"}}, dto)
	})

	t.Run("flatten skips a type without a block", func(t *testing.T) {
		t.Parallel()
		d, err := NewResourceData(sch, nil, WithIsDataSource())
		require.NoError(t, err)
		dto := map[string]any{"endpoint_type": "jolokia", "user_config": map[string]any{"server": "x"}}
		require.NoError(t, FlattenUserConfig("endpoint_type")(d, dto))
		assert.Equal(t, map[string]any{"endpoint_type": "jolokia"}, dto)
	})
}

func TestKeepSetValues(t *testing.T) {
	t.Parallel()

	sch := userConfigTestSchema().Properties["datadog_user_config"]
	rsp := map[string]any{"site": "datadoghq.com", "opensearch": map[string]any{"index_stats_enabled": true}}

	t.Run("nested block not set", func(t *testing.T) {
		t.Parallel()
		got, ok := keepSetValues(sch, rsp, []any{map[string]any{"site": "x"}}, false)
		require.True(t, ok)
		assert.Equal(t, map[string]any{"site": "datadoghq.com"}, got)
	})

	t.Run("no known value", func(t *testing.T) {
		t.Parallel()
		_, ok := keepSetValues(sch, rsp, nil, false)
		assert.False(t, ok)
	})

	t.Run("nil response value", func(t *testing.T) {
		t.Parallel()
		got, ok := keepSetValues(sch, map[string]any{"site": nil}, []any{map[string]any{"site": "x"}}, false)
		require.True(t, ok)
		assert.Equal(t, map[string]any{}, got)
	})

	t.Run("no schema", func(t *testing.T) {
		t.Parallel()
		_, ok := keepSetValues(nil, rsp, rsp, false)
		assert.False(t, ok)
	})

	t.Run("list objects without a known one are dropped", func(t *testing.T) {
		t.Parallel()
		tables := sch.Items.Properties["tables"]
		got, ok := keepSetValues(tables, []any{
			map[string]any{"name": "foo", "auto_offset_reset": "earliest"},
			map[string]any{"name": "bar", "auto_offset_reset": "earliest"},
		}, []any{map[string]any{"name": "foo"}}, false)
		require.True(t, ok)
		assert.Equal(t, []any{map[string]any{"name": "foo"}}, got)
	})

	t.Run("grow keeps the list objects added outside of Terraform", func(t *testing.T) {
		t.Parallel()
		tables := sch.Items.Properties["tables"]
		topic := map[string]any{"name": "t2", "partition": 1}
		got, ok := keepSetValues(tables, []any{
			map[string]any{"name": "foo", "auto_offset_reset": "earliest", "topics": []any{map[string]any{"name": "t1"}, topic}},
			map[string]any{"name": "bar", "auto_offset_reset": "earliest"},
		}, []any{map[string]any{"name": "foo", "topics": []any{map[string]any{"name": "t1"}}}}, true)
		require.True(t, ok)
		assert.Equal(t, []any{
			map[string]any{"name": "foo", "topics": []any{map[string]any{"name": "t1"}, topic}},
			map[string]any{"name": "bar", "auto_offset_reset": "earliest"},
		}, got)
	})

	t.Run("grow keeps an empty list empty", func(t *testing.T) {
		t.Parallel()
		tables := sch.Items.Properties["tables"]
		got, ok := keepSetValues(tables, []any{map[string]any{"name": "foo"}}, []any{}, true)
		require.True(t, ok)
		assert.Equal(t, []any{}, got)
	})
}

// The API keeps the options missing in the request: removing a block option changes only the state.
func TestExpandUserConfigRemovedBlocks(t *testing.T) {
	t.Parallel()

	table := func(topics ...any) map[string]any {
		return map[string]any{"name": "foo", "topics": topics}
	}
	block := func(opts map[string]any) []any {
		v := map[string]any{"site": "datadoghq.com"}
		maps.Copy(v, opts)
		return []any{v}
	}
	state := block(map[string]any{
		"tables":       []any{table(map[string]any{"name": "t1"}), map[string]any{"name": "bar"}},
		"opensearch":   []any{map[string]any{"index_stats_enabled": true}},
		"datadog_tags": []any{"a"},
	})
	cases := []struct {
		name    string
		plan    []any
		config  []any // the plan by default
		changed bool
	}{
		{name: "removed list of blocks", plan: block(map[string]any{"opensearch": state[0].(map[string]any)["opensearch"], "datadog_tags": []any{"a"}})},
		{
			name:   "empty list of blocks and block",
			plan:   block(map[string]any{"tables": []any{}, "opensearch": []any{}, "datadog_tags": []any{"a"}}),
			config: block(map[string]any{"datadog_tags": []any{"a"}}),
		},
		{name: "removed one block", plan: block(map[string]any{"tables": []any{table(map[string]any{"name": "t1"})}, "datadog_tags": []any{"a"}}), changed: true},
		{name: "removed nested list of blocks", plan: block(map[string]any{"tables": []any{table(), map[string]any{"name": "bar"}}, "datadog_tags": []any{"a"}}), changed: true},
		{name: "cleared list of strings", plan: block(map[string]any{"datadog_tags": []any{}}), changed: true},
		{name: "changed option", plan: block(map[string]any{"site": "datadoghq.eu", "datadog_tags": []any{"a"}}), changed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := map[string]any{"id": "my-endpoint", "endpoint_type": "datadog", "datadog_user_config": tc.plan}
			cfg := tc.config
			if cfg == nil {
				cfg = tc.plan
			}
			config := map[string]any{"id": "my-endpoint", "endpoint_type": "datadog", "datadog_user_config": cfg}
			st := map[string]any{"id": "my-endpoint", "endpoint_type": "datadog", "datadog_user_config": state}
			d, err := NewResourceData(userConfigTestSchema(), nil, WithTestPlan(plan), WithTestState(st), WithTestConfig(config))
			require.NoError(t, err)

			var req struct {
				UserConfig map[string]any `json:"user_config"`
			}
			err = d.Expand(&req, ExpandUserConfig("endpoint_type"))
			if tc.changed {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrNoChanges)
		})
	}
}
