package protocore

import (
	"errors"
	"maps"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResourceDataRequiresReplace(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":       {Type: SchemaTypeString, Computed: true},
			"checksum": {Type: SchemaTypeString, Computed: true},
		},
	}

	d, err := NewData(sch, []string{"id"})
	require.NoError(t, err)

	d.RequiresReplace("checksum", "checksum")
	require.Equal(t, []string{"checksum"}, d.RequiresReplaceKeys())

	// A typo in the attribute name is a bug in the resource, not a user error.
	require.Panics(t, func() { d.RequiresReplace("nope") })
}

func TestDereference(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		value           any
		want            any
		wantErrorSubstr string
	}{
		{name: "nil", value: nil, want: nil},
		{name: "string", value: "hello", want: "hello"},
		{name: "int", value: 42, want: 42},
		{name: "bool", value: true, want: true},
		{name: "float64", value: 3.14, want: 3.14},
		{name: "slice", value: []string{"a", "b"}, want: []string{"a", "b"}},
		{name: "map", value: map[string]int{"x": 1}, want: map[string]int{"x": 1}},
		{name: "pointer to string", value: new("hello"), want: "hello"},
		{name: "pointer to int", value: new(42), want: 42},
		{name: "pointer to bool", value: new(true), want: true},
		{name: "pointer to float64", value: new(3.14), want: 3.14},
		{name: "pointer to slice", value: new([]string{"a", "b"}), want: []string{"a", "b"}},
		{name: "pointer to map", value: new(map[string]int{"x": 1}), want: map[string]int{"x": 1}},
		{name: "pointer to pointer to string", value: new(new("hello")), wantErrorSubstr: "pointer to pointer"},
		{name: "3 pointers to string", value: new(new(new("hello"))), wantErrorSubstr: "pointer to pointer"},
		{name: "nil pointer", value: (*string)(nil), want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dereference(tt.value)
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

func TestNormalizeAnyPreservesEmptyMapStringValues(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"message": {Type: SchemaTypeString},
			"labels": {
				Type:  SchemaTypeMap,
				Items: &Schema{Type: SchemaTypeString},
			},
			"list": {
				Type:  SchemaTypeList,
				Items: &Schema{Type: SchemaTypeString},
			},
			"set": {
				Type:  SchemaTypeSet,
				Items: &Schema{Type: SchemaTypeString},
			},
		},
	}

	got, err := normalizeAny(sch, map[string]any{
		"message": "",
		"labels":  map[string]string{"empty": "", "value": "present"},
		"list":    []string{""},
		"set":     []string{""},
	}, false, true, false)
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"message": nil,
		"labels":  map[string]any{"empty": "", "value": "present"},
		"list":    []any{nil},
		"set":     []any{nil},
	}, got)
}

// A required string set to "" in the configuration must be "" in the state, e.g., a tag value.
func TestNormalizeStateValueRequiredEmptyString(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeSet,
		Items: &Schema{
			Type: SchemaTypeObject,
			Properties: map[string]*Schema{
				"key":      {Type: SchemaTypeString},
				"value":    {Type: SchemaTypeString, Required: true},
				"nullable": {Type: SchemaTypeString, Required: true, Nullable: true},
			},
		},
	}

	got, err := normalizeStateValue("tag", sch, []any{
		map[string]any{"key": "", "value": "", "nullable": ""},
		map[string]any{"key": "env", "value": "prod", "nullable": "foo"},
	}, false)
	require.NoError(t, err)
	require.Equal(t, []any{
		map[string]any{"key": nil, "value": "", "nullable": nil},
		map[string]any{"key": "env", "value": "prod", "nullable": "foo"},
	}, got)
}

func TestResourceDataKeepsEmptyUserConfigStrings(t *testing.T) {
	t.Parallel()

	block := map[string]any{"site": "", "datadog_tags": []any{""}}
	check := func(t *testing.T, d ResourceData) {
		_, ok := d.GetOk("endpoint_type")
		require.False(t, ok, "an empty string outside a user config is removed")
		require.Equal(t, []any{block}, d.Get("datadog_user_config"))
	}

	t.Run("set", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(userConfigTestSchema(), nil, WithState(map[string]any{}))
		require.NoError(t, err)
		require.NoError(t, d.Set("endpoint_type", ""))
		require.NoError(t, d.Set("datadog_user_config", block))
		check(t, d)
	})

	t.Run("flatten", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(userConfigTestSchema(), nil, WithIsDataSource(), WithState(map[string]any{}))
		require.NoError(t, err)
		require.NoError(t, d.Flatten(map[string]any{"endpoint_type": "", "datadog_user_config": block}))
		check(t, d)
	})
}

func TestResourceDataGetConfigOkDoesNotFallBack(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":    {Type: SchemaTypeString, Computed: true},
			"value": {Type: SchemaTypeString},
			"items": {Type: SchemaTypeSet, Items: &Schema{Type: SchemaTypeString}},
		},
	}
	rd, err := NewData(
		sch,
		[]string{"id"},
		withTestConfig(map[string]any{"value": "configured", "items": []string{}}),
		WithPlan(map[string]any{"value": "planned"}),
		WithState(map[string]any{"id": "example", "value": "stored"}),
	)
	require.NoError(t, err)

	value, ok := rd.GetConfigOk("value")
	require.True(t, ok)
	require.Equal(t, "configured", value)
	items, ok := rd.GetConfigOk("items")
	require.True(t, ok, "an explicitly configured empty collection must remain distinguishable from omission")
	require.Empty(t, items)
	_, ok = rd.GetConfigOk("id")
	require.False(t, ok)
}

func TestGetReadsConfigOnlyForWriteOnlyFieldsWithPlan(t *testing.T) {
	t.Parallel()

	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"disk_space":            {Type: SchemaTypeString},
		"additional_disk_space": {Type: SchemaTypeString},
		"password_wo":           {Type: SchemaTypeString, WriteOnly: true},
	}}
	config := map[string]any{"disk_space": "100GiB", "password_wo": "secret"}
	plan := map[string]any{"additional_disk_space": "10GiB"}
	state := map[string]any{"disk_space": "90GiB"}
	d, err := NewData(sch, nil, WithPlan(plan), withTestConfig(config), WithState(state))
	require.NoError(t, err)
	require.Empty(t, d.Get("disk_space"))
	require.Equal(t, "10GiB", d.Get("additional_disk_space"))
	require.Equal(t, "secret", d.Get("password_wo"))

	d, err = NewData(sch, nil, WithState(state))
	require.NoError(t, err)
	require.Equal(t, "90GiB", d.Get("disk_space"))
}

func TestResourceDataGetConfigOkWithoutConfig(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"value": {Type: SchemaTypeString},
		},
	}
	rd, err := NewData(
		sch,
		nil,
		WithState(map[string]any{"value": "stored"}),
	)
	require.NoError(t, err)

	v, ok := rd.GetConfigOk("value")
	require.False(t, ok, "state-only reads must not treat state as configuration")
	require.Empty(t, v, "the zero value, as for any missing value")
}

func TestResourceDataGetStateOk(t *testing.T) {
	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id": {Type: SchemaTypeString, Computed: true},
	}}

	t.Run("create with checkpointed ID has no prior state", func(t *testing.T) {
		d, err := NewData(sch, []string{"id"}, WithPlan(map[string]any{}))
		require.NoError(t, err)
		require.NoError(t, d.SetID("new-id"))
		require.Equal(t, "new-id", d.ID())
		_, ok := d.GetStateOk("id")
		require.False(t, ok)
	})

	t.Run("update retains prior ID after migration", func(t *testing.T) {
		d, err := NewData(sch, []string{"id"},
			WithState(map[string]any{"id": "legacy-id"}),
			WithPlan(map[string]any{"id": "new-id"}),
		)
		require.NoError(t, err)
		id, ok := d.GetStateOk("id")
		require.True(t, ok)
		require.Equal(t, "legacy-id", id)
		require.Equal(t, "legacy-id", d.GetState("id"))
	})
}

// TestResourceDataHasChangeNestedNulls ModifyPlan keeps the nulls of the plan, which the state has none of,
// e.g., {"foo": "a", "bar": null} is {"foo": "a"} in the state.
func TestResourceDataHasChangeNestedNulls(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id": {Type: SchemaTypeString, Computed: true},
			"config": {
				Type:     SchemaTypeList,
				IsObject: true,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"foo": {Type: SchemaTypeString},
						"bar": {Type: SchemaTypeString},
					},
				},
			},
		},
	}

	cases := []struct {
		name string
		bar  any
		want bool
	}{
		{name: "null", bar: Null, want: false},
		{name: "unknown", bar: Unknown, want: true},
		{name: "value", bar: "b", want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rd, err := NewData(sch, []string{"id"},
				WithPlan(map[string]any{"id": "x", "config": []any{map[string]any{"foo": "a", "bar": tc.bar}}}),
				WithState(map[string]any{"id": "x", "config": []any{map[string]any{"foo": "a"}}}),
			)
			require.NoError(t, err)
			require.Equal(t, tc.want, rd.HasChange("config"))
		})
	}
}

// TestResourceDataHasChangeUnknown an unknown value is a change, whatever the state, e.g., null or "".
func TestResourceDataHasChangeUnknown(t *testing.T) {
	t.Parallel()

	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":             {Type: SchemaTypeString, Computed: true},
		"project_vpc_id": {Type: SchemaTypeString},
	}}
	unknown := Unknown
	for name, state := range map[string]map[string]any{
		"null":  {"id": "x"},
		"empty": {"id": "x", "project_vpc_id": ""},
		"value": {"id": "x", "project_vpc_id": "my-project/vpc"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rd, err := NewData(sch, []string{"id"},
				WithPlan(map[string]any{"id": "x", "project_vpc_id": unknown}),
				WithState(state),
			)
			require.NoError(t, err)
			require.True(t, rd.HasChange("project_vpc_id"))
		})
	}
}

// TestResourceDataGetOkSplitsCompositeID verifies that GetOk derives id-field
// component values by splitting the composite "id" string from state when the
// components are not stored as their own top-level fields (e.g. legacy state
// produced by older provider versions, or right after import).
func TestResourceDataGetOkSplitsCompositeID(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":      {Type: SchemaTypeString, Computed: true},
			"project": {Type: SchemaTypeString},
			"vpc_id":  {Type: SchemaTypeString},
		},
	}
	idFields := []string{"project", "vpc_id"}

	cases := []struct {
		name        string
		plan        map[string]any
		state       map[string]any
		wantProject string
		wantVPC     string
	}{
		{
			// Read/Delete flow: only state, and state has only the composite id.
			name:        "no_plan_components_derived_from_composite_id",
			state:       map[string]any{"id": "my-proj/vpc-123"},
			wantProject: "my-proj",
			wantVPC:     "vpc-123",
		},
		{
			// Update flow: plan is set but does not carry id components;
			// they must still be derived from state's composite id for API calls.
			name:        "update_with_plan_still_derives_id_components",
			plan:        map[string]any{},
			state:       map[string]any{"id": "my-proj/vpc-123"},
			wantProject: "my-proj",
			wantVPC:     "vpc-123",
		},
		{
			// When the component is stored directly in state, that value wins
			// over splitting the (potentially stale) composite id.
			name: "direct_state_field_takes_precedence_over_split",
			state: map[string]any{
				"id":      "stale/old",
				"project": "fresh-proj",
				"vpc_id":  "fresh-vpc",
			},
			wantProject: "fresh-proj",
			wantVPC:     "fresh-vpc",
		},
		{
			// Some resources allow changing id-field components on Update
			// (the new values arrive via the plan). The plan is checked before
			// state so those new values are picked up — otherwise we'd send
			// stale ids from state to the API.
			name: "plan_takes_precedence_over_state",
			plan: map[string]any{
				"project": "plan-proj",
				"vpc_id":  "plan-vpc",
			},
			state: map[string]any{
				"id":      "state-proj/state-vpc",
				"project": "state-proj",
				"vpc_id":  "state-vpc",
			},
			wantProject: "plan-proj",
			wantVPC:     "plan-vpc",
		},
		{
			// No state at all: nothing to fall back to.
			name:        "no_state_returns_zero",
			wantProject: "",
			wantVPC:     "",
		},
		{
			// State has neither the components nor a composite id.
			name:        "empty_state_returns_zero",
			state:       map[string]any{},
			wantProject: "",
			wantVPC:     "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rd, err := NewData(sch, idFields,
				WithPlan(tc.plan),
				WithState(tc.state),
			)
			require.NoError(t, err)

			require.Equal(t, tc.wantProject, rd.Get("project"), "project")
			require.Equal(t, tc.wantVPC, rd.Get("vpc_id"), "vpc_id")
		})
	}
}

func TestResourceDataFlattenOptionalIDFields(t *testing.T) {
	t.Parallel()
	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":      {Type: SchemaTypeString, Computed: true},
		"project": {Type: SchemaTypeString},
		"name":    {Type: SchemaTypeString},
		"region":  {Type: SchemaTypeString},
	}}
	newData := func(t *testing.T) ResourceData {
		t.Helper()
		d, err := NewData(sch, []string{"project", "name", "region"},
			WithIdentityFieldsOptional([]string{"name", "region"}), WithState(map[string]any{}))
		require.NoError(t, err)
		return d
	}

	t.Run("all fields present", func(t *testing.T) {
		d := newData(t)
		require.NoError(t, d.Flatten(map[string]any{"project": "project", "name": "example", "region": "region"}))
		require.Equal(t, "project/example/region", d.ID())
	})

	t.Run("optional suffix omitted", func(t *testing.T) {
		d := newData(t)
		require.NoError(t, d.Flatten(map[string]any{"project": "project", "name": "example"}))
		require.Equal(t, "project/example", d.ID())
	})

	t.Run("all optional fields omitted", func(t *testing.T) {
		d := newData(t)
		require.NoError(t, d.Flatten(map[string]any{"project": "project"}))
		require.Equal(t, "project", d.ID())
	})

	t.Run("middle field omitted", func(t *testing.T) {
		d := newData(t)
		err := d.Flatten(map[string]any{"project": "project", "region": "region"})
		require.ErrorContains(t, err, "preceding optional field")
		require.Empty(t, d.ID())
	})

	t.Run("required field omitted", func(t *testing.T) {
		d := newData(t)
		require.ErrorContains(t, d.Flatten(map[string]any{"name": "example"}), `no value for id field "project"`)
		require.Empty(t, d.ID())
	})
}

// TestResourceDataFlattenRemovesEmptyComputedBlocks verifies that Flatten strips
// unconfigured computed object blocks from resources but keeps them for data sources.
func TestResourceDataFlattenRemovesEmptyComputedBlocks(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":   {Type: SchemaTypeString, Computed: true},
			"name": {Type: SchemaTypeString},
			"metadata": {
				Type:     SchemaTypeList,
				IsObject: true,
				Computed: true,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"key": {Type: SchemaTypeString, Computed: true},
					},
				},
			},
		},
	}
	flattenIn := map[string]any{
		"name": "my-resource",
		"metadata": []any{
			map[string]any{"key": "value"},
		},
	}

	t.Run("resource omits unconfigured computed block", func(t *testing.T) {
		rd, err := NewData(sch, []string{"name"},
			WithDeclaredOnly(),
			WithState(map[string]any{"name": "my-resource"}),
			withTestConfig(map[string]any{"name": "my-resource"}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))

		_, ok := rd.GetOk("metadata")
		require.False(t, ok)
	})

	t.Run("resource keeps unconfigured computed block without WithDeclaredOnly", func(t *testing.T) {
		rd, err := NewData(sch, []string{"name"},
			WithState(map[string]any{"name": "my-resource"}),
			withTestConfig(map[string]any{"name": "my-resource"}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))

		_, ok := rd.GetOk("metadata")
		require.True(t, ok)
	})

	t.Run("resource removes stale unconfigured computed block", func(t *testing.T) {
		rd, err := NewData(sch, []string{"name"},
			WithState(map[string]any{
				"name":     "my-resource",
				"metadata": []any{map[string]any{"key": "stale"}},
			}),
			withTestConfig(map[string]any{"name": "my-resource"}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{"name": "my-resource"}))

		_, ok := rd.GetOk("metadata")
		require.False(t, ok)
	})

	t.Run("resource keeps configured computed block", func(t *testing.T) {
		configMetadata := []any{
			map[string]any{"key": "configured"},
		}

		rd, err := NewData(sch, []string{"name"},
			WithPlan(map[string]any{
				"name":     "my-resource",
				"metadata": configMetadata,
			}),
			withTestConfig(map[string]any{
				"name":     "my-resource",
				"metadata": configMetadata,
			}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{
			"name":     "my-resource",
			"metadata": configMetadata,
		}))

		got, ok := rd.GetOk("metadata")
		require.True(t, ok)
		require.Equal(t, configMetadata, got)
	})

	t.Run("data source keeps computed block", func(t *testing.T) {
		rd, err := NewData(sch, []string{"name"},
			WithIsDataSource(),
			WithState(map[string]any{"name": "my-resource"}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))

		got, ok := rd.GetOk("metadata")
		require.True(t, ok)
		require.Equal(t, flattenIn["metadata"], got)
	})
}

func TestUserConfigChanges(t *testing.T) {
	t.Parallel()

	userBlock := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"backup_hour": {Type: SchemaTypeInt},
			"pg_version":  {Type: SchemaTypeString},
			"ip_filter":   {Type: SchemaTypeSet, Items: &Schema{Type: SchemaTypeString}},
			"dns":         {Type: SchemaTypeList, Items: &Schema{Type: SchemaTypeString}},
			"rules": {
				Type: SchemaTypeList,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"name":    {Type: SchemaTypeString, Required: true},
						"port":    {Type: SchemaTypeInt, Default: 8080},
						"enabled": {Type: SchemaTypeBool},
						"match": {
							Type:     SchemaTypeList,
							IsObject: true,
							Items: &Schema{
								Type:       SchemaTypeObject,
								Properties: map[string]*Schema{"header": {Type: SchemaTypeString}},
							},
						},
					},
				},
			},
			"ip_filter_object": {
				Type: SchemaTypeSet,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"network":     {Type: SchemaTypeString, Required: true},
						"description": {Type: SchemaTypeString},
					},
				},
			},
			"pglookout": {
				Type:     SchemaTypeList,
				IsObject: true,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"max_failover_replication_time_lag": {Type: SchemaTypeInt},
					},
				},
			},
		},
	}

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":              {Type: SchemaTypeString, Computed: true},
			"foo_user_config": {Type: SchemaTypeList, IsObject: true, Items: userBlock},
		},
	}

	fullStateBlock := map[string]any{
		"backup_hour": 16,
		"pg_version":  "16",
		"ip_filter":   []any{"0.0.0.0/0"},
		"pglookout":   []any{map[string]any{"max_failover_replication_time_lag": 60}},
	}

	cases := []struct {
		name   string
		plan   map[string]any // the state by default, as the options keep the state values
		config map[string]any
		state  map[string]any
		want   []string
	}{
		{
			name:   "config omits user config block",
			config: map[string]any{"id": "svc"},
			state:  map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
		{
			name: "configured option matches state",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"backup_hour": 16}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
		{
			name: "O2: configured int differs",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"backup_hour": 10}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"backup_hour": 16}}},
			want:  []string{"backup_hour"},
		},
		{
			name: "O6: configured int unknown",
			plan: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"backup_hour": Unknown}}},
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"backup_hour": Unknown,
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"backup_hour": 16}}},
			want:  []string{"backup_hour"},
		},
		{
			name: "O5: null option is not a configured change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"pg_version":    Null,
					"not_in_schema": Null,
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"pg_version": "16"}}},
		},
		{
			// The API replaces a list, so sending the item without the field clears it
			name: "set item field removed is a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"ip_filter_object": []any{map[string]any{
					"network":     "10.0.0.0/8",
					"description": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "10.0.0.0/8", "description": "office"},
			}}}},
			want: []string{"ip_filter_object"},
		},
		{
			name: "set item without the field matches state",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"ip_filter_object": []any{map[string]any{
					"network":     "10.0.0.0/8",
					"description": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "10.0.0.0/8"},
			}}}},
		},
		{
			name: "set items in another order match state",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"ip_filter_object": []any{
					map[string]any{"network": "10.0.0.0/8", "description": "office"},
					map[string]any{"network": "172.16.0.0/12", "description": Null},
				}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "172.16.0.0/12", "description": ""},
				map[string]any{"network": "10.0.0.0/8", "description": "office"},
			}}}},
		},
		{
			name: "set item without the field matches the empty string SDKv2 stored",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"ip_filter_object": []any{map[string]any{
					"network":     "10.0.0.0/8",
					"description": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "10.0.0.0/8", "description": ""},
			}}}},
		},
		{
			name: "list item field removed is a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name": "a",
					"port": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "port": 80},
			}}}},
			want: []string{"rules"},
		},
		{
			name: "I3: list item without the fields matches SDKv2 zeros in state",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name":    "a",
					"port":    Null,
					"enabled": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "port": 0, "enabled": false},
			}}}},
		},
		{
			name: "list item without a field matches the API default SDKv2 stored",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name": "a",
					"port": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "port": 8080},
			}}}},
		},
		{
			name: "list item unknown field is a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name": "a",
					"port": Unknown,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "port": 80},
			}}}},
			want: []string{"rules"},
		},
		{
			// Unlike a top-level object block, an object in a list item is replaced
			name: "nested object in a list item loses a field",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name":  "a",
					"match": []any{map[string]any{"header": Null}},
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "match": []any{map[string]any{"header": "x"}}},
			}}}},
			want: []string{"rules"},
		},
		{
			name: "nested block removed from a list item is a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{map[string]any{
					"name":  "a",
					"match": Null,
				}}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "match": []any{map[string]any{"header": "x"}}},
			}}}},
			want: []string{"rules"},
		},
		{
			name: "list items in another order are a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{
					map[string]any{"name": "a"},
					map[string]any{"name": "b"},
				}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "b"},
				map[string]any{"name": "a"},
			}}}},
			want: []string{"rules"},
		},
		{
			name: "L2: list of scalars in another order is a change",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"dns": []any{"a", "b"}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"dns": []any{"b", "a"}}}},
			want:  []string{"dns"},
		},
		{
			name: "L3: set of scalars in another order is not a change",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"ip_filter": []any{"10.0.0.0/8", "0.0.0.0/0"}}},
			},
			state: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"ip_filter": []any{"0.0.0.0/0", "10.0.0.0/8"}}},
			},
		},
		{
			name: "L4: removed list of scalars is not a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"dns": Null,
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"dns": []any{"a"}}}},
		},
		{
			name: "removed list of objects is not a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"rules": Null,
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "port": 80},
			}}}},
		},
		{
			name: "configured bool true to false is a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{"rules": []any{
					map[string]any{"name": "a", "enabled": false},
				}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"rules": []any{
				map[string]any{"name": "a", "enabled": true},
			}}}},
			want: []string{"rules"},
		},
		{
			name: "L1: configured set differs",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"ip_filter": []any{"10.0.0.0/8"}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter": []any{"0.0.0.0/0"}}}},
			want:  []string{"ip_filter"},
		},
		{
			name: "empty nested block is not a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"pglookout": []any{map[string]any{
						"max_failover_replication_time_lag": Null,
					}},
				}},
			},
			state: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"backup_hour": 16}},
			},
		},
		{
			name: "nested block option differs",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"pglookout": []any{map[string]any{"max_failover_replication_time_lag": 30}},
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
			want:  []string{"pglookout"},
		},
		{
			// The framework passes an absent block as null, see NullifyCollectionBlocks
			name:   "null user config block is not a change",
			config: map[string]any{"id": "svc", "foo_user_config": Null},
			state:  map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
		{
			name: "null nested block is not a change",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"backup_hour": 16,
					"pglookout":   Null,
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
		{
			name: "L5: emptied set option is a change",
			config: map[string]any{
				"id":              "svc",
				"foo_user_config": []any{map[string]any{"ip_filter": []any{}}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
			want:  []string{"ip_filter"},
		},
		{
			name: "config has more blocks than the state",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"pglookout": []any{
						map[string]any{"max_failover_replication_time_lag": 60},
						map[string]any{"max_failover_replication_time_lag": 30},
					},
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
			want:  []string{"pglookout"},
		},
		{
			name: "block with only null placeholders",
			config: map[string]any{
				"id": "svc",
				"foo_user_config": []any{map[string]any{
					"backup_hour": Null,
					"pg_version":  Null,
					"ip_filter":   Null,
					"pglookout": []any{map[string]any{
						"max_failover_replication_time_lag": Null,
					}},
				}},
			},
			state: map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},

		{
			name:   "cleared ip_filter is a change",
			plan:   map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter": []any{}}}},
			config: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{}}},
			state:  map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter": []any{"10.0.0.0/8"}}}},
			want:   []string{"ip_filter"},
		},
		{
			name:   "removed ip_filter_object is a change",
			plan:   map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{}}},
			config: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{}}},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "10.0.0.0/8"},
			}}}},
			want: []string{"ip_filter_object"},
		},
		{
			name:   "removed default ip_filter_object is not a change",
			plan:   map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{}}},
			config: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{}}},
			state: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"ip_filter_object": []any{
				map[string]any{"network": "0.0.0.0/0"},
				map[string]any{"network": "::/0"},
			}}}},
		},
		{
			name: "removed nested block is not a change",
			plan: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{
				"backup_hour": 16,
				"pg_version":  "16",
				"ip_filter":   []any{"0.0.0.0/0"},
				"pglookout":   []any{},
			}}},
			config: map[string]any{"id": "svc", "foo_user_config": []any{map[string]any{"backup_hour": 16}}},
			state:  map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
		{
			name:   "O11: removed user config block is not a change",
			plan:   map[string]any{"id": "svc"},
			config: map[string]any{"id": "svc"},
			state:  map[string]any{"id": "svc", "foo_user_config": []any{fullStateBlock}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := tc.plan
			if plan == nil {
				plan = tc.state
			}
			rd, err := NewData(sch, []string{"id"},
				WithPlan(plan),
				WithState(tc.state),
				withTestRawConfig(tc.config),
			)
			require.NoError(t, err)
			require.Equal(t, tc.want, rd.UserConfigChanges("foo_user_config"))
		})
	}
}

// withTestRawConfig sets the config as the framework does: the raw config keeps the null and unknown values.
func withTestRawConfig(raw map[string]any) DataOpt {
	return func(d *Data) error {
		d.configRaw = raw
		d.config, _ = withoutValues(raw).(map[string]any)
		return nil
	}
}

func withoutValues(v any) any {
	switch v := v.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			if _, ok := item.(Marker); !ok {
				result[k] = withoutValues(item)
			}
		}
		return result
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			result[i] = withoutValues(item)
		}
		return result
	}
	return v
}

func TestResourceDataSingletonObjectBlocks(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"name": {Type: SchemaTypeString},
			"config": {
				Type:     SchemaTypeList,
				IsObject: true,
				Items: &Schema{
					Type: SchemaTypeObject,
					Properties: map[string]*Schema{
						"retention_ms": {Type: SchemaTypeString},
					},
				},
			},
		},
	}

	expand := func(t *testing.T, plan map[string]any) (map[string]any, error) {
		t.Helper()

		rd, err := NewData(sch, []string{"name"}, WithPlan(plan))
		require.NoError(t, err)

		var out map[string]any
		err = rd.Expand(&out)
		return out, err
	}

	t.Run("allows missing object block", func(t *testing.T) {
		got, err := expand(t, map[string]any{"name": "topic"})

		require.NoError(t, err)
		require.Equal(t, map[string]any{"name": "topic"}, got)
	})

	t.Run("allows one object block", func(t *testing.T) {
		got, err := expand(t, map[string]any{
			"name": "topic",
			"config": []any{
				map[string]any{"retention_ms": "1000"},
			},
		})

		require.NoError(t, err)
		require.Equal(t, map[string]any{
			"name": "topic",
			"config": map[string]any{
				"retention_ms": "1000",
			},
		}, got)
	})

	t.Run("rejects multiple object blocks", func(t *testing.T) {
		_, err := expand(t, map[string]any{
			"name": "topic",
			"config": []any{
				map[string]any{"retention_ms": "1000"},
				map[string]any{"retention_ms": "2000"},
			},
		})

		require.Error(t, err)
		require.Contains(t, err.Error(), "expected at most one object, got 2")
	})
}

func TestResourceDataExpandWithoutChanges(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"id":                  {Type: SchemaTypeString, Computed: true},
			"name":                {Type: SchemaTypeString},
			"enabled":             {Type: SchemaTypeBool},
			"description":         {Type: SchemaTypeString, Computed: true},
			"password_wo":         {Type: SchemaTypeString, WriteOnly: true},
			"password_wo_version": {Type: SchemaTypeInt},
			"version":             {Type: SchemaTypeInt},
			"default_acl":         {Type: SchemaTypeBool, Computed: true, CreateOnly: true},
			"config": {
				Type:     SchemaTypeList,
				IsObject: true,
				Computed: true,
				Items: &Schema{
					Type:       SchemaTypeObject,
					Properties: map[string]*Schema{"retention": {Type: SchemaTypeString, Computed: true}},
				},
			},
			"timeouts": {
				Type:       SchemaTypeObject,
				Properties: map[string]*Schema{"update": {Type: SchemaTypeString}},
			},
		},
	}
	type request struct {
		Name        string         `json:"name,omitempty"`
		Enabled     bool           `json:"enabled,omitempty"`
		Description *string        `json:"description,omitempty"`
		Password    *string        `json:"password,omitempty"`
		DefaultACL  *bool          `json:"default_acl,omitempty"`
		Config      map[string]any `json:"config,omitempty"`
	}
	state := func() map[string]any {
		return map[string]any{
			"id":          "foo",
			"name":        "foo",
			"enabled":     true,
			"description": "bar",
			"version":     1,
			"default_acl": true,
			"config":      []any{map[string]any{"retention": "1"}},
		}
	}
	// Like a lookup of a deleted billing group card
	lookupName := func(d ResourceData, dto map[string]any) error {
		if d.Get("name") == "foo" {
			return errors.New("name not found")
		}
		return nil
	}
	writeOnly := func(d ResourceData, dto map[string]any) error {
		if v, ok := d.GetOk("password_wo"); ok {
			dto["password"] = v
		}
		return nil
	}

	cases := []struct {
		name      string
		plan      func(map[string]any)
		config    map[string]any
		modifiers []MapModifier
		changed   bool
	}{
		{name: "same values"},
		{name: "R7: timeouts", plan: func(m map[string]any) { m["timeouts"] = map[string]any{"update": "20m"} }},
		{name: "R8: computed field unknown until apply", plan: func(m map[string]any) { delete(m, "description") }},
		{name: "removed computed block", plan: func(m map[string]any) { delete(m, "config") }},
		{name: "changed computed block", plan: func(m map[string]any) {
			m["config"] = []any{map[string]any{"retention": "2"}}
		}, changed: true},
		{name: "changed field", plan: func(m map[string]any) { m["name"] = "baz" }, changed: true},
		{name: "zero value", plan: func(m map[string]any) { m["enabled"] = false }, changed: true},
		{name: "removed field", plan: func(m map[string]any) { delete(m, "name") }, changed: true},
		{name: "field outside the request", plan: func(m map[string]any) { m["version"] = 2 }, changed: true},
		{name: "R6: changed create-only field alone is no API call", plan: func(m map[string]any) { m["default_acl"] = false }},
		{name: "R9: write-only value without its version", config: map[string]any{"password_wo": "secret"}, modifiers: []MapModifier{writeOnly}},
		{name: "modifiers don't run for the state", plan: func(m map[string]any) { m["name"] = "baz" }, modifiers: []MapModifier{lookupName}, changed: true},
		{name: "modifiers don't run without changes", modifiers: []MapModifier{lookupName}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			plan := state()
			if tc.plan != nil {
				tc.plan(plan)
			}
			d, err := NewData(sch, nil, WithPlan(plan), WithState(state()), withTestConfig(tc.config))
			require.NoError(t, err)

			err = d.Expand(new(request), tc.modifiers...)
			if tc.changed {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrNoChanges)
		})
	}

	t.Run("R1: a changed field is sent", func(t *testing.T) {
		t.Parallel()
		plan := state()
		plan["name"] = "baz"
		d, err := NewData(sch, nil, WithPlan(plan), WithState(state()))
		require.NoError(t, err)
		update := new(request)
		require.NoError(t, d.Expand(update))
		require.Equal(t, "baz", update.Name)
	})

	t.Run("R9: write-only value is sent with a new version", func(t *testing.T) {
		t.Parallel()
		st := state()
		st["password_wo_version"] = 1
		plan := state()
		plan["password_wo_version"] = 2
		d, err := NewData(sch, nil,
			WithPlan(plan),
			WithState(st),
			withTestConfig(map[string]any{
				"password_wo":         "rotated",
				"password_wo_version": 2,
			}),
		)
		require.NoError(t, err)
		update := new(request)
		require.NoError(t, d.Expand(update, writeOnly))
		require.Equal(t, "rotated", *update.Password)
	})

	t.Run("create", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(sch, nil, WithPlan(state()))
		require.NoError(t, err)
		require.NoError(t, d.Expand(new(request)))
	})

	t.Run("R6: create-only field is sent on create only", func(t *testing.T) {
		t.Parallel()
		plan := state()
		plan["name"] = "baz"
		d, err := NewData(sch, nil, WithPlan(plan), WithState(state()))
		require.NoError(t, err)
		update := new(request)
		require.NoError(t, d.Expand(update))
		require.Nil(t, update.DefaultACL)

		delete(plan, "id")
		d, err = NewData(sch, nil, WithPlan(plan))
		require.NoError(t, err)
		create := new(request)
		require.NoError(t, d.Expand(create))
		require.Equal(t, new(true), create.DefaultACL)
	})
}

func TestResourceDataHoistedFields(t *testing.T) {
	t.Parallel()

	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"pg_allow_replication": {Type: SchemaTypeBool, HoistedFrom: "access_control"},
			"valkey_acl_keys":      {Type: SchemaTypeList, Items: &Schema{Type: SchemaTypeString}, HoistedFrom: "access_control"},
			"username":             {Type: SchemaTypeString},
			"id":                   {Type: SchemaTypeString, Computed: true},
		},
	}

	t.Run("R10: expand nests the fields after the modifiers", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(sch, nil, WithPlan(map[string]any{
			"username":        "u",
			"valkey_acl_keys": []any{"k"},
		}))
		require.NoError(t, err)
		setReplication := func(_ ResourceData, dto map[string]any) error {
			dto["pg_allow_replication"] = true
			return nil
		}
		var out map[string]any
		require.NoError(t, d.Expand(&out, setReplication))
		require.Equal(t, map[string]any{
			"username": "u",
			"access_control": map[string]any{
				"pg_allow_replication": true,
				"valkey_acl_keys":      []any{"k"},
			},
		}, out)
	})

	t.Run("expand sends no object without the fields", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(sch, nil, WithPlan(map[string]any{"username": "u"}))
		require.NoError(t, err)
		var out map[string]any
		require.NoError(t, d.Expand(&out))
		require.Equal(t, map[string]any{"username": "u"}, out)
	})

	t.Run("flatten lifts the fields before the modifiers", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(sch, []string{"username"}, WithState(map[string]any{}))
		require.NoError(t, err)
		rsp := map[string]any{
			"username": "u",
			"access_control": map[string]any{
				"valkey_acl_keys": []any{"k"},
				"redis_acl_keys":  []any{"r"},
				"username":        "nested",
			},
		}
		var seen map[string]any
		record := func(_ ResourceData, dto map[string]any) error {
			seen = maps.Clone(dto)
			return nil
		}
		require.NoError(t, d.Flatten(rsp, record))
		require.Equal(t, map[string]any{"username": "u", "valkey_acl_keys": []any{"k"}}, seen)
		require.Equal(t, "u", d.Get("username"))
		require.Equal(t, []any{"k"}, d.Get("valkey_acl_keys"))
	})

	t.Run("R10: flatten keeps the state of an omitted field", func(t *testing.T) {
		t.Parallel()
		d, err := NewData(sch, []string{"username"}, WithState(map[string]any{"username": "u", "valkey_acl_keys": []any{"k"}}))
		require.NoError(t, err)
		require.NoError(t, d.Flatten(map[string]any{"username": "u", "access_control": map[string]any{}}))
		require.Equal(t, []any{"k"}, d.Get("valkey_acl_keys"))
	})

	t.Run("has change hoisted", func(t *testing.T) {
		t.Parallel()
		state := map[string]any{"username": "u", "pg_allow_replication": false}
		changed, err := NewData(sch, nil, WithState(state), WithPlan(map[string]any{"username": "u", "pg_allow_replication": true}))
		require.NoError(t, err)
		require.True(t, changed.HasChangeHoisted("access_control"))
		require.False(t, changed.HasChangeHoisted("other"))

		rootOnly, err := NewData(sch, nil, WithState(state), WithPlan(map[string]any{"username": "v", "pg_allow_replication": false}))
		require.NoError(t, err)
		require.False(t, rootOnly.HasChangeHoisted("access_control"))
	})
}

func withTestConfig(config map[string]any) DataOpt {
	return WithConfig(config, config)
}

// TestGetOkSources covers where GetOk reads a value in each operation, see the ResourceData table.
func TestGetOkSources(t *testing.T) {
	t.Parallel()

	str := &Schema{Type: SchemaTypeString}
	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":          {Type: SchemaTypeString, Computed: true},
		"project":     str,
		"name":        str,
		"description": str,
		"password_wo": {Type: SchemaTypeString, WriteOnly: true},
	}}
	type m = map[string]any
	tests := []struct {
		name   string
		opts   []DataOpt
		key    string
		want   any
		wantOk bool
	}{
		{
			name: "create reads the plan, not the config",
			opts: []DataOpt{WithPlan(m{"description": "planned"}), withTestConfig(m{"description": "configured"})},
			key:  "description", want: "planned", wantOk: true,
		},
		{
			name: "create reads a write-only field from the config: the plan never has it",
			opts: []DataOpt{WithPlan(m{}), withTestConfig(m{"password_wo": "secret"})},
			key:  "password_wo", want: "secret", wantOk: true,
		},
		{
			name: "create doesn't read other fields from the config",
			opts: []DataOpt{WithPlan(m{}), withTestConfig(m{"description": "configured"})},
			key:  "description", want: "",
		},
		{
			name: "read reads the state",
			opts: []DataOpt{WithState(m{"description": "stored"})},
			key:  "description", want: "stored", wantOk: true,
		},
		{
			name: "a stored null is unset",
			opts: []DataOpt{WithState(m{"description": nil})},
			key:  "description", want: "",
		},
		{
			name: "update doesn't bring back a value the plan removes",
			opts: []DataOpt{WithPlan(m{}), WithState(m{"description": "stored"})},
			key:  "description", want: "",
		},
		{
			name: "update reads the ID from the state",
			opts: []DataOpt{WithPlan(m{}), WithState(m{"id": "p/n"})},
			key:  "id", want: "p/n", wantOk: true,
		},
		{
			name: "update reads an ID field from the state",
			opts: []DataOpt{WithPlan(m{}), WithState(m{"project": "p"})},
			key:  "project", want: "p", wantOk: true,
		},
		{
			name: "an ID field missing in the state comes from the ID",
			opts: []DataOpt{WithState(m{"id": "p/n"})},
			key:  "name", want: "n", wantOk: true,
		},
		{
			name: "a data source reads the config",
			opts: []DataOpt{WithIsDataSource(), withTestConfig(m{"description": "input"})},
			key:  "description", want: "input", wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d, err := NewData(sch, []string{"project", "name"}, tt.opts...)
			require.NoError(t, err)
			got, ok := d.GetOk(tt.key)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantOk, ok)
		})
	}
}

// Data writes to its own copies: the tool's maps keep what it passed.
func TestDataCopiesInputs(t *testing.T) {
	t.Parallel()

	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":   {Type: SchemaTypeString, Computed: true},
		"name": {Type: SchemaTypeString},
		"tags": {Type: SchemaTypeList, Items: &Schema{Type: SchemaTypeString}},
	}}
	plan := map[string]any{"name": "a", "tags": []any{"x"}}
	d, err := NewData(sch, nil, WithPlan(plan))
	require.NoError(t, err)

	require.NoError(t, d.Set("name", "b"))
	d.Result()["tags"].([]any)[0] = "y"
	require.Equal(t, map[string]any{"name": "a", "tags": []any{"x"}}, plan)
	require.Equal(t, "b", d.Get("name"))

	empty, err := NewData(sch, nil, WithPlan(nil))
	require.NoError(t, err)
	require.False(t, empty.HasPlan(), "no plan stays no plan")
	require.EqualError(t, empty.Set("name", "b"), `can't set "name": the data has no plan, state or config`)
	require.EqualError(t, empty.Flatten(map[string]any{"name": "b"}), "can't flatten: the data has no plan, state or config")
}

func TestGetOk(t *testing.T) {
	t.Parallel()

	str := &Schema{Type: SchemaTypeString}
	sch := &Schema{
		Type: SchemaTypeObject,
		Properties: map[string]*Schema{
			"name":   str,
			"count":  {Type: SchemaTypeInt},
			"tags":   {Type: SchemaTypeSet, Items: str},
			"labels": {Type: SchemaTypeMap, Items: str},
			"rules": {Type: SchemaTypeList, Items: &Schema{
				Type:       SchemaTypeObject,
				Properties: map[string]*Schema{"port": {Type: SchemaTypeInt}},
			}},
		},
	}
	data := map[string]any{
		"count":  "3",
		"tags":   []any{"a"},
		"labels": map[string]any{"env": "prod"},
		"rules":  []any{map[string]any{"port": 80}},
	}

	tests := []struct {
		name    string
		data    any
		path    string
		want    any
		wantOk  bool
		wantErr string
	}{
		{name: "list item field", path: "rules.0.port", want: 80, wantOk: true},
		{name: "map value", path: "labels.env", want: "prod", wantOk: true},
		{name: "scalar as stored", path: "count", want: "3", wantOk: true},
		{name: "absent field is zero", path: "name", want: "", wantOk: false},
		{name: "absent map key is zero", path: "labels.region", want: "", wantOk: false},
		// The zero value has the type of the path, not of the missing parent: "rules" is a list, "port" an int.
		{name: "index out of range is zero", path: "rules.1.port", want: 0, wantOk: false},
		{name: "field of an empty list is zero", data: map[string]any{"rules": []any{}}, path: "rules.0.port", want: 0},
		{name: "field of an absent list is zero", data: map[string]any{}, path: "rules.0.port", want: 0},
		{name: "null list is zero", data: map[string]any{"rules": nil}, path: "rules.0.port", want: 0},
		{name: "marker is zero", data: map[string]any{"rules": []any{Unknown}}, path: "rules.0.port", want: 0},
		{name: "empty path", path: "", wantErr: "key is empty"},
		{name: "past a scalar", path: "count.x.y", wantErr: `invalid path "count.x.y": int has no field "x"`},
		{name: "set index", path: "tags.0", wantErr: "set indexing is not supported"},
		{name: "bad index", path: "rules.first.port", wantErr: `invalid index "first"`},
		{name: "negative index", path: "rules.-1.port", wantErr: `invalid index "-1"`},
		{name: "unknown field", path: "rules.0.host", wantErr: `key "host" at path "rules.0.host" not found in schema`},
		// A wrong path fails even when there is no data to read.
		{name: "unknown field of an absent list", data: map[string]any{}, path: "rules.0.host", wantErr: `key "host"`},
		{name: "bad index of an absent list", data: map[string]any{}, path: "rules.x.port", wantErr: `invalid index "x"`},
		{name: "not an object", data: []any{}, path: "name", wantErr: "expected object"},
		{name: "not a list", data: map[string]any{"rules": "x"}, path: "rules.0.port", wantErr: "expected list"},
		{name: "not a map", data: map[string]any{"labels": "x"}, path: "labels.env", wantErr: "expected map"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := any(data)
			if tt.data != nil {
				d = tt.data
			}
			got, _, ok, err := getOk(sch, d, tt.path)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantOk, ok)
		})
	}
	_, _, _, err := getOk(nil, data, "name")
	require.ErrorContains(t, err, "schema is nil")
}

func TestResourceDataExpandRemovedFields(t *testing.T) {
	scalar := func(kind SchemaType) *Schema { return &Schema{Type: kind} }
	collection := func(kind SchemaType) *Schema {
		return &Schema{Type: kind, Items: scalar(SchemaTypeString)}
	}
	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":       {Type: SchemaTypeString, Computed: true},
		"string":   scalar(SchemaTypeString),
		"list":     collection(SchemaTypeList),
		"set":      collection(SchemaTypeSet),
		"map":      collection(SchemaTypeMap),
		"bool":     scalar(SchemaTypeBool),
		"int":      scalar(SchemaTypeInt),
		"float":    scalar(SchemaTypeFloat),
		"computed": {Type: SchemaTypeString, Computed: true},
		"min_one":  {Type: SchemaTypeString, ZeroNotAllowed: true},
	}}
	state := map[string]any{
		"id":       "foo",
		"string":   "a",
		"list":     []any{"a"},
		"set":      []any{"a"},
		"map":      map[string]any{"a": "b"},
		"bool":     true,
		"int":      1,
		"float":    1.5,
		"computed": "a",
		"min_one":  "a",
	}
	d, err := NewData(sch, nil, WithPlan(map[string]any{"id": "foo"}), WithState(state))
	require.NoError(t, err)
	var sent map[string]any
	require.NoError(t, d.Expand(&sent))

	cases := []struct {
		name, field string
		want        any
	}{
		{name: "R2: removed string is sent empty", field: "string", want: ""},
		{name: "R2: removed list is sent empty", field: "list", want: []any{}},
		{name: "R2: removed set is sent empty", field: "set", want: []any{}},
		{name: "R2: removed map is sent empty", field: "map", want: map[string]any{}},
		{name: "R3: removed bool isn't sent", field: "bool"},
		{name: "R3: removed int isn't sent", field: "int"},
		{name: "R3: removed float isn't sent", field: "float"},
		{name: "R4: removed computed field isn't sent", field: "computed"},
		{name: "R5: removed field without a zero isn't sent", field: "min_one"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, ok := sent[tc.field]
			if tc.want == nil {
				require.False(t, ok, "%v", v)
				return
			}
			require.Equal(t, tc.want, v)
		})
	}
}

func TestResourceDataFlattenFields(t *testing.T) {
	sch := &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{
		"id":   {Type: SchemaTypeString, Computed: true},
		"name": {Type: SchemaTypeString},
	}}
	flatten := func(t *testing.T, rsp map[string]any) ResourceData {
		t.Helper()
		d, err := NewData(sch, nil, WithState(map[string]any{"id": "foo", "name": "a"}))
		require.NoError(t, err)
		require.NoError(t, d.Flatten(rsp))
		return d
	}

	t.Run("R11: a value changed outside Terraform is stored", func(t *testing.T) {
		require.Equal(t, "b", flatten(t, map[string]any{"id": "foo", "name": "b"}).Get("name"))
	})

	t.Run("R12: an empty string is stored as null", func(t *testing.T) {
		d := flatten(t, map[string]any{"id": "foo", "name": ""}).(*Data)
		require.Nil(t, d.Result()["name"])
	})
}
