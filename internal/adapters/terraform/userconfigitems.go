package terraform

import (
	"context"
	"maps"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// UserConfigItemsPlanModifier plans the items of a user config list or set of objects, e.g., ip_filter_object,
// from the config. The generator sets it on the outermost ones, it plans the nested ones.
//
// An update merges the user config into the stored one: an object merges recursively and keeps the keys
// it doesn't get, a list, of scalars or objects, is replaced. Terraform plans a computed field removed from
// the config with its state value: right for an object, wrong for a list item, which the update drops.
//
//	| Case                                                 | Plan                      | Sent                | Remote     |
//	|------------------------------------------------------|---------------------------|---------------------|------------|
//	| Object: remove a field, e.g., foo = true             | no diff                   | nothing             | kept       |
//	| Object: foo = true -> false                          | false                     | foo: false          | false      |
//	| Object: remove a block, e.g., public_access {}       | the state drops it        | nothing             | kept       |
//	| Object: changed outside Terraform, configured        | the config value          | the config value    | restored   |
//	| Object: changed outside Terraform, not configured    | no diff                   | nothing             | kept       |
//	| List of scalars: reorder                             | the new order             | the list            | replaced   |
//	| Set of scalars: reorder                              | no diff                   | nothing             | kept       |
//	| List or set of scalars: remove it                    | no diff                   | nothing             | kept       |
//	| List or set of objects: remove it                    | the state drops it        | nothing             | kept       |
//	| ip_filter*: remove the default, e.g., 0.0.0.0/0      | no diff, a block: dropped | nothing             | kept       |
//	| ip_filter*: remove another list                      | [], a block: dropped      | ip_filter: []       | cleared    |
//	| Item: remove a field, e.g., description = "office"   | unknown                   | the item without it | cleared    |
//	| Item: remove a field the state has unset, e.g., ""   | no diff                   | the state value     | kept       |
//	| Item: a nested list or object loses a field          | unknown                   | the item without it | cleared    |
//	| Item: remove a nested block                          | the state drops it        | the item without it | cleared    |
//	| Item: unknown field                                  | unknown                   | the resolved value  | that value |
//	| Set item: unknown field, remove a zero field         | unknown                   | the item without it | cleared    |
//	| Set item: unset field changed outside Terraform      | unknown                   | the item without it | cleared    |
//	| List item: unset field changed outside Terraform     | no diff                   | nothing             | kept       |
//	| Set items: the same configured fields                | no diff                   | nothing             | kept       |
//	| Items: another item changes                          | each item as above        | the whole list      | replaced   |
//	| Set items: another order                             | no diff                   | nothing             | kept       |
//	| List items: another order                            | check required fields     | the whole list      | replaced   |
//	| Create                                               | the config                | the config          | the config |
//
// The item rows are this modifier's, the others are the plan of Terraform with UserConfigChanges,
// IPFilterPlanModifier and keepConfigured. "Remote" is what the API keeps.
// SDKv2 stored zero, i.e., "", 0, false or [], or the API default, see protocore.Schema.Default, for an unset field of an item:
// the plan keeps it to avoid a diff, and an update sends it, which the API may reject, e.g., 0 below a minimum.
// Any other removed field is unknown, not null: the API might set a default.
// A list item gets the state at its index, only its API defaults if the required scalars differ.
// A set item gets the first state item with its known configured scalars,
// preferably without a removed field other than an unset one; nested collections don't count. With an unknown scalar, it might get
// any state item at apply, or none, so its removed fields are unknown.
// The nested plan modifiers can't do it: the framework matches the set items of the config, plan and state by index.
// A read keeps the unset fields of a set item, but drops them from a list item, see keepSetValues.
// The internal schema of the resource has the API defaults.
func UserConfigItemsPlanModifier(schemaInternal func() *protocore.Schema) interface {
	planmodifier.List
	planmodifier.Set
} {
	return userConfigItemsPlanModifier{schemaInternal: sync.OnceValue(schemaInternal)}
}

type userConfigItemsPlanModifier struct {
	schemaInternal func() *protocore.Schema
}

func (userConfigItemsPlanModifier) Description(context.Context) string {
	return "Plans the user config items from the config, as the update replaces them."
}

func (m userConfigItemsPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m userConfigItemsPlanModifier) PlanModifyList(ctx context.Context, req planmodifier.ListRequest, rsp *planmodifier.ListResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v, diags := planItem(ctx, req.ConfigValue, req.StateValue, m.schemaAt(req.Path))
	rsp.Diagnostics.Append(diags...)
	if l, ok := v.(basetypes.ListValue); ok && !rsp.Diagnostics.HasError() {
		rsp.PlanValue = l
	}
}

func (m userConfigItemsPlanModifier) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, rsp *planmodifier.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v, diags := planItem(ctx, req.ConfigValue, req.StateValue, m.schemaAt(req.Path))
	rsp.Diagnostics.Append(diags...)
	if s, ok := v.(basetypes.SetValue); ok && !rsp.Diagnostics.HasError() {
		rsp.PlanValue = s
	}
}

// schemaAt returns the internal schema of the value at the path, or nil.
func (m userConfigItemsPlanModifier) schemaAt(p path.Path) *protocore.Schema {
	sch := m.schemaInternal()
	for _, step := range p.Steps() {
		if sch == nil {
			return nil
		}
		if name, ok := step.(path.PathStepAttributeName); ok {
			sch = sch.Properties[string(name)]
		} else {
			sch = sch.Items
		}
	}
	return sch
}

// planItem plans a config value of a list item with its state, see UserConfigItemsPlanModifier.
// The state is nil or null for a new item, and unknown for an item that can't be matched until apply.
func planItem(ctx context.Context, config, state attr.Value, sch *protocore.Schema) (attr.Value, diag.Diagnostics) {
	if config.IsNull() || config.IsUnknown() {
		return config, nil
	}
	if sch == nil {
		sch = new(protocore.Schema)
	}

	unknownState := state != nil && state.IsUnknown()
	var diags diag.Diagnostics
	switch c := config.(type) {
	case basetypes.ObjectValue:
		s, _ := state.(basetypes.ObjectValue)
		attrs := maps.Clone(c.Attributes())
		for k, v := range attrs {
			st := s.Attributes()[k]
			if unknownState {
				st = unknownOf(ctx, v)
			}

			// Blocks can't be unknown: a removed one is null
			var block bool
			switch b := v.(type) {
			case basetypes.ListValue:
				_, block = b.ElementType(ctx).(basetypes.ObjectTypable)
			case basetypes.SetValue:
				_, block = b.ElementType(ctx).(basetypes.ObjectTypable)
			}

			switch {
			case !v.IsNull():
				var d diag.Diagnostics
				attrs[k], d = planItem(ctx, v, st, sch.Properties[k])
				diags.Append(d...)
			case st == nil || st.IsNull() || block:
			case isUnset(sch.Properties[k], st):
				attrs[k] = st
			default:
				attrs[k] = unknownOf(ctx, v)
			}
		}
		v, d := types.ObjectValue(c.AttributeTypes(ctx), attrs)
		diags.Append(d...)
		return v, diags
	case basetypes.ListValue:
		var states []attr.Value
		if s, ok := state.(basetypes.ListValue); ok {
			states = s.Elements()
		}

		items := make([]attr.Value, len(c.Elements()))
		for i, v := range c.Elements() {
			var st attr.Value
			switch {
			case unknownState:
				st = unknownOf(ctx, v)
			case i < len(states):
				st = listItemState(ctx, v, states[i], sch.Items)
			}
			var d diag.Diagnostics
			items[i], d = planItem(ctx, v, st, sch.Items)
			diags.Append(d...)
		}
		v, d := types.ListValue(c.ElementType(ctx), items)
		diags.Append(d...)
		return v, diags
	case basetypes.SetValue:
		var states []attr.Value
		if s, ok := state.(basetypes.SetValue); ok {
			states = s.Elements()
		}

		item := sch.Items
		if item == nil {
			item = new(protocore.Schema)
		}

		items := make([]attr.Value, len(c.Elements()))
		for i, v := range c.Elements() {
			var st attr.Value
			if unknownState {
				st = unknownOf(ctx, v)
			}

			// A state item with the known configured scalars of the item, preferably without a removed field, see isUnset,
			// e.g., {network = "10.0.0.0/8"} gets {"10.0.0.0/8", null} rather than {"10.0.0.0/8", "office"}
			o, _ := v.(basetypes.ObjectValue)
			var first attr.Value
			for _, s := range states {
				so, _ := s.(basetypes.ObjectValue)
				match, unknown, removed := true, false, false
				for k, a := range o.Attributes() {
					switch a.(type) {
					case basetypes.ObjectValue, basetypes.ListValue, basetypes.SetValue, basetypes.MapValue:
						continue
					}
					sa := so.Attributes()[k]
					switch {
					case a.IsUnknown():
						unknown = true
					case !a.IsNull():
						match = match && a.Equal(sa)
					case sa != nil && !sa.IsNull() && !isUnset(item.Properties[k], sa):
						removed = true
					}
				}
				if !match {
					continue
				}
				if unknown {
					st = unknownOf(ctx, v)
					break
				}
				if !removed {
					st = s
					break
				}
				if first == nil {
					first = s
				}
			}
			if st == nil {
				st = first
			}

			var d diag.Diagnostics
			items[i], d = planItem(ctx, v, st, item)
			diags.Append(d...)
		}
		v, d := types.SetValue(c.ElementType(ctx), items)
		diags.Append(d...)
		return v, diags
	}
	return config, nil
}

// A list update can move an item into another's slot, or change its required scalars, e.g., a Kafka table's name.
// Then the item keeps only the API defaults of the state: another value, e.g., acks = 0, may not be its own.
func listItemState(ctx context.Context, config, state attr.Value, sch *protocore.Schema) attr.Value {
	item, ok := config.(basetypes.ObjectValue)
	old, isObject := state.(basetypes.ObjectValue)
	if !ok || !isObject || old.IsNull() || old.IsUnknown() || sch == nil {
		return state
	}

	changed := false
	for name, value := range item.Attributes() {
		p := sch.Properties[name]
		if p == nil || !p.Required || !p.Type.IsPrimitive() || value.Equal(old.Attributes()[name]) {
			continue
		}
		if value.IsUnknown() {
			return unknownOf(ctx, config)
		}
		changed = true
	}
	if !changed {
		return state
	}

	attrs := maps.Clone(old.Attributes())
	for k, v := range attrs {
		if isDefault(sch.Properties[k], v) {
			continue
		}
		t := v.Type(ctx)
		null, err := t.ValueFromTerraform(ctx, tftypes.NewValue(t.TerraformType(ctx), nil))
		if err != nil {
			return nil
		}
		attrs[k] = null
	}
	return types.ObjectValueMust(old.AttributeTypes(ctx), attrs)
}

// isUnset tells if the state value of an item field is one an update without the field leaves:
// zero, or the API default, e.g., auto_offset_reset = "earliest". SDKv2 stored either for an unset field.
func isUnset(sch *protocore.Schema, v attr.Value) bool {
	return isZeroValue(v) || isDefault(sch, v)
}

func isDefault(sch *protocore.Schema, v attr.Value) bool {
	if v.IsNull() || v.IsUnknown() {
		return false
	}

	switch x := v.(type) {
	case basetypes.StringValue:
		return sch.IsDefault(x.ValueString())
	case basetypes.BoolValue:
		return sch.IsDefault(x.ValueBool())
	case basetypes.Int64Value:
		return sch.IsDefault(x.ValueInt64())
	case basetypes.Float64Value:
		return sch.IsDefault(x.ValueFloat64())
	}
	return false
}

// isZeroValue tells if the state value is "", 0, false or an empty collection, which SDKv2 stored for unset.
func isZeroValue(v attr.Value) bool {
	if v.IsNull() || v.IsUnknown() {
		return false
	}

	switch x := v.(type) {
	case basetypes.StringValue:
		return x.ValueString() == ""
	case basetypes.BoolValue:
		return !x.ValueBool()
	case basetypes.Int64Value:
		return x.ValueInt64() == 0
	case basetypes.Float64Value:
		return x.ValueFloat64() == 0
	case basetypes.NumberValue:
		return x.ValueBigFloat().Sign() == 0
	case basetypes.ListValue:
		return len(x.Elements()) == 0
	case basetypes.SetValue:
		return len(x.Elements()) == 0
	case basetypes.MapValue:
		return len(x.Elements()) == 0
	}
	return false
}

// unknownOf returns an unknown value of the type of v.
func unknownOf(ctx context.Context, v attr.Value) attr.Value {
	t := v.Type(ctx)
	u, err := t.ValueFromTerraform(
		ctx,
		tftypes.NewValue(t.TerraformType(ctx), tftypes.UnknownValue),
	)
	if err != nil {
		return v
	}
	return u
}
