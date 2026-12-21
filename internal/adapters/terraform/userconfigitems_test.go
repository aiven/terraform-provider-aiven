package terraform

import (
	"context"
	"maps"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestUserConfigItemsPlanModifier(t *testing.T) {
	ctx := context.Background()
	ruleType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"name":  types.StringType,
		"value": types.StringType,
	}}
	itemType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"network":     types.StringType,
		"description": types.StringType,
		"port":        types.Int64Type,
		"enabled":     types.BoolType,
		"ratio":       types.Float64Type,
		"tags":        types.ListType{ElemType: types.StringType},
		"options":     types.ObjectType{AttrTypes: ruleType.AttrTypes},
		"rule":        types.ListType{ElemType: ruleType},
	}}

	// item returns an item with the given attributes, the others are null
	item := func(attrs map[string]attr.Value) attr.Value {
		all := map[string]attr.Value{}
		for k, typ := range itemType.AttrTypes {
			v, err := typ.ValueFromTerraform(ctx, tftypes.NewValue(typ.TerraformType(ctx), nil))
			require.NoError(t, err)
			all[k] = v
		}
		maps.Copy(all, attrs)
		return types.ObjectValueMust(itemType.AttrTypes, all)
	}
	rule := func(name, value attr.Value) attr.Value {
		return types.ObjectValueMust(ruleType.AttrTypes, map[string]attr.Value{"name": name, "value": value})
	}
	office := map[string]attr.Value{
		"network":     types.StringValue("10.0.0.0/8"),
		"description": types.StringValue("office"),
	}
	vpn := map[string]attr.Value{
		"network":     types.StringValue("172.16.0.0/12"),
		"description": types.StringValue("vpn"),
	}
	with := func(base map[string]attr.Value, k string, v attr.Value) map[string]attr.Value {
		m := maps.Clone(base)
		m[k] = v
		return m
	}

	// The API defaults: port = 8080, ratio = 0.5, rule.value = "y"
	modifier := UserConfigItemsPlanModifier(func() *protocore.Schema {
		items := &protocore.Schema{Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
			"port":  {Type: protocore.SchemaTypeInt, Default: 8080},
			"ratio": {Type: protocore.SchemaTypeFloat, Default: 0.5},
			"rule": {Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
				"value": {Type: protocore.SchemaTypeString, Default: "y"},
			}}},
		}}}
		userConfig := &protocore.Schema{Type: protocore.SchemaTypeList, IsObject: true, Items: &protocore.Schema{
			Type:       protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{"items": items},
		}}
		return &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{"foo_user_config": userConfig}}
	})
	itemsPath := path.Root("foo_user_config").AtListIndex(0).AtName("items")

	cases := []struct {
		name     string
		config   []attr.Value
		state    []attr.Value // nil is no state: create
		want     []attr.Value
		listOnly bool
		setOnly  bool
	}{
		{
			name:   "create plans the config",
			config: []attr.Value{item(with(office, "description", types.StringNull()))},
			want:   []attr.Value{item(with(office, "description", types.StringNull()))},
		},
		{
			name:   "removed field is unknown",
			config: []attr.Value{item(with(office, "description", types.StringNull()))},
			state:  []attr.Value{item(office)},
			want:   []attr.Value{item(with(office, "description", types.StringUnknown()))},
		},
		{
			name:   "removed field keeps the zero state values SDKv2 stored",
			config: []attr.Value{item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8")})},
			state: []attr.Value{item(map[string]attr.Value{
				"network":     types.StringValue("10.0.0.0/8"),
				"description": types.StringValue(""),
				"port":        types.Int64Value(0),
				"enabled":     types.BoolValue(false),
				"ratio":       types.Float64Value(0),
				"tags":        types.ListValueMust(types.StringType, nil),
			})},
			want: []attr.Value{item(map[string]attr.Value{
				"network":     types.StringValue("10.0.0.0/8"),
				"description": types.StringValue(""),
				"port":        types.Int64Value(0),
				"enabled":     types.BoolValue(false),
				"ratio":       types.Float64Value(0),
				"tags":        types.ListValueMust(types.StringType, nil),
			})},
		},
		{
			// SDKv2 stored the defaults the API returned
			name:   "removed field keeps the API default the state has",
			config: []attr.Value{item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8")})},
			state: []attr.Value{item(map[string]attr.Value{
				"network": types.StringValue("10.0.0.0/8"),
				"port":    types.Int64Value(8080),
				"ratio":   types.Float64Value(0.5),
			})},
			want: []attr.Value{item(map[string]attr.Value{
				"network": types.StringValue("10.0.0.0/8"),
				"port":    types.Int64Value(8080),
				"ratio":   types.Float64Value(0.5),
			})},
		},
		{
			name: "nested list item keeps the API default the state has",
			config: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringNull()),
			})))},
			state: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringValue("y")),
			})))},
			want: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringValue("y")),
			})))},
		},
		{
			name:   "removed non-zero scalars and list are unknown",
			config: []attr.Value{item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8")})},
			state: []attr.Value{item(map[string]attr.Value{
				"network": types.StringValue("10.0.0.0/8"),
				"port":    types.Int64Value(80),
				"enabled": types.BoolValue(true),
				"tags":    types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")}),
			})},
			want: []attr.Value{item(map[string]attr.Value{
				"network": types.StringValue("10.0.0.0/8"),
				"port":    types.Int64Unknown(),
				"enabled": types.BoolUnknown(),
				"tags":    types.ListUnknown(types.StringType),
			})},
		},
		{
			name: "nested object loses a field",
			config: []attr.Value{item(with(office, "options",
				rule(types.StringValue("a"), types.StringNull())))},
			state: []attr.Value{item(with(office, "options",
				rule(types.StringValue("a"), types.StringValue("x"))))},
			want: []attr.Value{item(with(office, "options",
				rule(types.StringValue("a"), types.StringUnknown())))},
		},
		{
			name: "nested list item loses a field",
			config: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringNull()),
			})))},
			state: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringValue("x")),
			})))},
			want: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringUnknown()),
			})))},
		},
		{
			// Blocks can't be unknown
			name:   "removed nested block is null",
			config: []attr.Value{item(office)},
			state: []attr.Value{item(with(office, "rule", types.ListValueMust(ruleType, []attr.Value{
				rule(types.StringValue("a"), types.StringValue("x")),
			})))},
			want: []attr.Value{item(office)},
		},
		{
			name:     "unknown field stays unknown",
			config:   []attr.Value{item(with(office, "description", types.StringUnknown()))},
			state:    []attr.Value{item(office)},
			want:     []attr.Value{item(with(office, "description", types.StringUnknown()))},
			listOnly: true,
		},
		{
			// The item might match another state item at apply, or none
			name: "set item with an unknown field has the removed fields unknown",
			config: []attr.Value{item(map[string]attr.Value{
				"network":     types.StringUnknown(),
				"description": types.StringNull(),
			})},
			state: []attr.Value{item(with(office, "description", types.StringValue("")))},
			want: []attr.Value{item(map[string]attr.Value{
				"network":     types.StringUnknown(),
				"description": types.StringUnknown(),
				"port":        types.Int64Unknown(),
				"enabled":     types.BoolUnknown(),
				"ratio":       types.Float64Unknown(),
				"tags":        types.ListUnknown(types.StringType),
				"options":     types.ObjectUnknown(ruleType.AttrTypes),
			})},
			setOnly: true,
		},
		{
			name:    "set item with an unknown field and no state item of its known fields is new",
			config:  []attr.Value{item(with(vpn, "description", types.StringUnknown()))},
			state:   []attr.Value{item(office)},
			want:    []attr.Value{item(with(vpn, "description", types.StringUnknown()))},
			setOnly: true,
		},
		{
			name: "another item changes",
			config: []attr.Value{
				item(with(office, "description", types.StringNull())),
				item(with(vpn, "description", types.StringNull())),
			},
			state: []attr.Value{item(office)},
			want: []attr.Value{
				item(with(office, "description", types.StringUnknown())),
				item(with(vpn, "description", types.StringNull())),
			},
		},
		{
			name: "set items in another order match by the configured values",
			config: []attr.Value{
				item(with(vpn, "description", types.StringNull())),
				item(office),
			},
			state: []attr.Value{
				item(office),
				item(with(vpn, "description", types.StringValue(""))),
			},
			want: []attr.Value{
				item(with(vpn, "description", types.StringValue(""))),
				item(office),
			},
			setOnly: true,
		},
		{
			name: "set items with the same network match the state item without a removed field",
			config: []attr.Value{
				item(office),
				item(with(office, "description", types.StringNull())),
			},
			state: []attr.Value{
				item(office),
				item(with(office, "description", types.StringNull())),
			},
			want: []attr.Value{
				item(office),
				item(with(office, "description", types.StringNull())),
			},
			setOnly: true,
		},
		{
			name:   "set item matches the state item with the API default rather than a removed set field",
			config: []attr.Value{item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8")})},
			state: []attr.Value{
				item(office),
				item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8"), "port": types.Int64Value(8080)}),
			},
			want: []attr.Value{
				item(map[string]attr.Value{"network": types.StringValue("10.0.0.0/8"), "port": types.Int64Value(8080)}),
			},
			setOnly: true,
		},
		{
			name: "set items with the same network match regardless of the state order",
			config: []attr.Value{
				item(office),
				item(with(office, "description", types.StringNull())),
			},
			state: []attr.Value{
				item(with(office, "description", types.StringNull())),
				item(office),
			},
			want: []attr.Value{
				item(office),
				item(with(office, "description", types.StringNull())),
			},
			setOnly: true,
		},
		{
			name: "list items match by index",
			config: []attr.Value{
				item(with(vpn, "description", types.StringNull())),
				item(with(office, "description", types.StringNull())),
			},
			state: []attr.Value{
				item(office),
				item(with(vpn, "description", types.StringValue(""))),
			},
			want: []attr.Value{
				item(with(vpn, "description", types.StringUnknown())),
				item(with(office, "description", types.StringValue(""))),
			},
			listOnly: true,
		},
	}

	for _, tc := range cases {
		if !tc.setOnly {
			t.Run("list/"+tc.name, func(t *testing.T) {
				state := types.ListNull(itemType)
				if tc.state != nil {
					state = types.ListValueMust(itemType, tc.state)
				}
				config := types.ListValueMust(itemType, tc.config)
				req := planmodifier.ListRequest{Path: itemsPath, ConfigValue: config, PlanValue: config, StateValue: state}
				rsp := &planmodifier.ListResponse{PlanValue: req.PlanValue}
				modifier.PlanModifyList(ctx, req, rsp)
				require.False(t, rsp.Diagnostics.HasError(), rsp.Diagnostics)
				require.Equal(t, types.ListValueMust(itemType, tc.want), rsp.PlanValue)
			})
		}
		if !tc.listOnly {
			t.Run("set/"+tc.name, func(t *testing.T) {
				state := types.SetNull(itemType)
				if tc.state != nil {
					state = types.SetValueMust(itemType, tc.state)
				}
				config := types.SetValueMust(itemType, tc.config)
				req := planmodifier.SetRequest{Path: itemsPath, ConfigValue: config, PlanValue: config, StateValue: state}
				rsp := &planmodifier.SetResponse{PlanValue: req.PlanValue}
				modifier.PlanModifySet(ctx, req, rsp)
				require.False(t, rsp.Diagnostics.HasError(), rsp.Diagnostics)
				require.ElementsMatch(t, tc.want, rsp.PlanValue.Elements())
			})
		}
	}

	t.Run("null or unknown config is left as is", func(t *testing.T) {
		set := types.SetValueMust(itemType, []attr.Value{item(office)})
		for _, config := range []types.Set{types.SetNull(itemType), types.SetUnknown(itemType)} {
			req := planmodifier.SetRequest{Path: itemsPath, ConfigValue: config, PlanValue: set, StateValue: set}
			rsp := &planmodifier.SetResponse{PlanValue: req.PlanValue}
			modifier.PlanModifySet(ctx, req, rsp)
			require.Equal(t, set, rsp.PlanValue)
		}

		list := types.ListValueMust(itemType, []attr.Value{item(office)})
		for _, config := range []types.List{types.ListNull(itemType), types.ListUnknown(itemType)} {
			req := planmodifier.ListRequest{Path: itemsPath, ConfigValue: config, PlanValue: list, StateValue: list}
			rsp := &planmodifier.ListResponse{PlanValue: req.PlanValue}
			modifier.PlanModifyList(ctx, req, rsp)
			require.Equal(t, list, rsp.PlanValue)
		}
	})
}

// Tables of clickhouse_kafka_user_config: acks defaults to -1, and 0 turns off acknowledgements.
// enabled defaults to true, so SDKv2's false for an unset one turns it off.
func TestUserConfigItemsPlanModifierTables(t *testing.T) {
	itemType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"name":    types.StringType,
		"format":  types.StringType,
		"acks":    types.Int64Type,
		"enabled": types.BoolType,
	}}
	item := func(name, format types.String, acks types.Int64, enabled types.Bool) attr.Value {
		return types.ObjectValueMust(itemType.AttrTypes, map[string]attr.Value{
			"name":    name,
			"format":  format,
			"acks":    acks,
			"enabled": enabled,
		})
	}
	table := func(name, format types.String, acks types.Int64) attr.Value {
		return item(name, format, acks, types.BoolNull())
	}
	toggle := func(name, format types.String, enabled types.Bool) attr.Value {
		return item(name, format, types.Int64Null(), enabled)
	}
	modifier := UserConfigItemsPlanModifier(func() *protocore.Schema {
		tables := &protocore.Schema{Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
			"name":    {Type: protocore.SchemaTypeString, Required: true},
			"format":  {Type: protocore.SchemaTypeString, Required: true},
			"acks":    {Type: protocore.SchemaTypeInt, Default: -1},
			"enabled": {Type: protocore.SchemaTypeBool, Default: true},
		}}}
		return &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{"tables": tables}}
	})
	// plan returns the planned first table
	plan := func(config, state []attr.Value) map[string]attr.Value {
		t.Helper()
		list := types.ListValueMust(itemType, config)
		req := planmodifier.ListRequest{
			Path:        path.Root("tables"),
			ConfigValue: list,
			PlanValue:   list,
			StateValue:  types.ListValueMust(itemType, state),
		}
		rsp := &planmodifier.ListResponse{PlanValue: req.PlanValue}
		modifier.PlanModifyList(t.Context(), req, rsp)
		require.False(t, rsp.Diagnostics.HasError(), rsp.Diagnostics)
		return rsp.PlanValue.Elements()[0].(types.Object).Attributes()
	}
	acks := func(config, state []attr.Value) attr.Value {
		t.Helper()
		return plan(config, state)["acks"]
	}
	enabled := func(config, state []attr.Value) attr.Value {
		t.Helper()
		return plan(config, state)["enabled"]
	}

	name, json, avro := types.StringValue, types.StringValue("json"), types.StringValue("avro")
	null, zero, minusOne := types.Int64Null(), types.Int64Value(0), types.Int64Value(-1)
	fast := table(name("fast"), json, zero)
	durable := table(name("durable"), json, null)

	// Dropping the first table must not turn off acknowledgements on the second.
	require.Equal(t, null, acks([]attr.Value{durable}, []attr.Value{fast, durable}))
	require.Equal(t, null, acks([]attr.Value{durable}, []attr.Value{fast}))
	require.True(t, acks([]attr.Value{table(types.StringUnknown(), json, null)}, []attr.Value{fast}).IsUnknown())
	require.Equal(t, zero, acks([]attr.Value{fast}, []attr.Value{durable}))
	require.Equal(t, zero, acks([]attr.Value{fast}, []attr.Value{fast}))

	// A removed field the state has unset is kept, see the "Item: remove a field the state has unset" row.
	require.Equal(t, zero, acks([]attr.Value{table(name("fast"), json, null)}, []attr.Value{fast}))
	require.Equal(t, minusOne, acks([]attr.Value{durable}, []attr.Value{table(name("durable"), json, minusOne)}))

	// Another format keeps the default only: no diff, and it's what an update without the field leaves.
	require.Equal(t, minusOne, acks([]attr.Value{table(name("durable"), avro, null)}, []attr.Value{table(name("durable"), json, minusOne)}))
	require.Equal(t, null, acks([]attr.Value{table(name("fast"), avro, null)}, []attr.Value{fast}))

	// The same for a bool: false isn't the default.
	unset, on, off := types.BoolNull(), types.BoolValue(true), types.BoolValue(false)
	require.Equal(t, unset, enabled([]attr.Value{toggle(name("durable"), json, unset)}, []attr.Value{toggle(name("fast"), json, off)}))
	require.Equal(t, on, enabled([]attr.Value{toggle(name("durable"), json, unset)}, []attr.Value{toggle(name("fast"), json, on)}))
	require.Equal(t, unset, enabled([]attr.Value{toggle(name("fast"), avro, unset)}, []attr.Value{toggle(name("fast"), json, off)}))
	require.Equal(t, off, enabled([]attr.Value{toggle(name("fast"), json, unset)}, []attr.Value{toggle(name("fast"), json, off)}))
	require.Equal(t, off, enabled([]attr.Value{toggle(name("durable"), json, off)}, []attr.Value{toggle(name("fast"), json, on)}))
}

func TestIsUnset(t *testing.T) {
	cases := []struct {
		sch  *protocore.Schema
		v    attr.Value
		want bool
	}{
		{sch: nil, v: types.StringValue(""), want: true},
		{sch: nil, v: types.StringValue("earliest"), want: false},
		{sch: &protocore.Schema{Default: "earliest"}, v: types.StringValue("earliest"), want: true},
		{sch: &protocore.Schema{Default: "earliest"}, v: types.StringValue("latest"), want: false},
		{sch: &protocore.Schema{Default: 1000000}, v: types.Int64Value(1000000), want: true},
		{sch: &protocore.Schema{Default: -1}, v: types.Int64Value(-1), want: true},
		{sch: &protocore.Schema{Default: 0.5}, v: types.Float64Value(0.5), want: true},
		{sch: &protocore.Schema{Default: true}, v: types.BoolValue(true), want: true},
		{sch: &protocore.Schema{Default: 1}, v: types.Int64Null(), want: false},
		{sch: &protocore.Schema{Default: 1}, v: types.Int64Unknown(), want: false},
		{sch: &protocore.Schema{Default: 1}, v: types.ListValueMust(types.Int64Type, []attr.Value{types.Int64Value(1)}), want: false},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, isUnset(tc.sch, tc.v), "%#v %#v", tc.sch, tc.v)
	}
}

func TestIsZeroValue(t *testing.T) {
	zero := []attr.Value{
		types.StringValue(""),
		types.BoolValue(false),
		types.Int64Value(0),
		types.Float64Value(0),
		types.ListValueMust(types.StringType, nil),
		types.SetValueMust(types.StringType, nil),
		types.MapValueMust(types.StringType, nil),
	}
	for _, v := range zero {
		require.True(t, isZeroValue(v), "%#v", v)
	}

	nonZero := []attr.Value{
		types.StringValue("a"),
		types.StringNull(),
		types.StringUnknown(),
		types.Float64Value(0.5),
		types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")}),
		types.ListNull(types.StringType),
	}
	for _, v := range nonZero {
		require.False(t, isZeroValue(v), "%#v", v)
	}
}
