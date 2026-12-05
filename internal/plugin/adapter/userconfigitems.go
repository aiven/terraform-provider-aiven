package adapter

import (
	"context"
	"maps"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// UserConfigItemsPlanModifier plans the items of a user config list or set of objects, e.g., ip_filter_object,
// from the config. The generator sets it on the outermost ones, it plans the nested ones.
//
// An update merges the user config into the stored one: an object merges recursively and keeps the keys
// it doesn't get, a list, of scalars or objects, is replaced. Terraform plans a computed field removed from
// the config with its state value: right for an object, wrong for a list item, which the update drops.
//
//	| Case                                                  | Plan                      | Sent                | Remote     |
//	|-------------------------------------------------------|---------------------------|---------------------|------------|
//	| Object: remove a field, e.g., foo = true              | no diff                   | nothing             | kept       |
//	| Object: foo = true -> false                           | false                     | foo: false          | false      |
//	| Object: remove a block, e.g., public_access {}        | the state drops it        | nothing             | kept       |
//	| Object: changed outside Terraform, configured         | the config value          | the config value    | restored   |
//	| Object: changed outside Terraform, not configured     | no diff                   | nothing             | kept       |
//	| List of scalars: reorder                              | the new order             | the list            | replaced   |
//	| Set of scalars: reorder                               | no diff                   | nothing             | kept       |
//	| List or set of scalars: remove it                     | no diff                   | nothing             | kept       |
//	| List or set of objects: remove it                     | the state drops it        | nothing             | kept       |
//	| ip_filter*: remove the default, e.g., 0.0.0.0/0       | no diff, a block: dropped | nothing             | kept       |
//	| ip_filter*: remove another list                       | [], a block: dropped      | ip_filter: []       | cleared    |
//	| Item: remove a field, e.g., description = "office"    | unknown                   | the item without it | cleared    |
//	| Item: remove a field the state has as zero or default | no diff                   | the state value     | kept       |
//	| Item: remove a non-computed field, e.g., a variant's  | null                      | the item without it | cleared    |
//	| Item: a nested list or object loses a field           | unknown                   | the item without it | cleared    |
//	| Item: remove a nested block                           | the state drops it        | the item without it | cleared    |
//	| Item: unknown field                                   | unknown                   | the resolved value  | that value |
//	| Set item: unknown field, remove a zero field          | unknown                   | the item without it | cleared    |
//	| Set item: unset field changed outside Terraform       | unknown                   | the item without it | cleared    |
//	| List item: unset field changed outside Terraform      | no diff                   | nothing             | kept       |
//	| Set items: the same configured fields                 | no diff                   | nothing             | kept       |
//	| Items: another item changes                           | each item as above        | the whole list      | replaced   |
//	| Set items: another order                              | no diff                   | nothing             | kept       |
//	| List items: another order                             | matched by index          | the whole list      | replaced   |
//	| Create                                                | the config                | the config          | the config |
//
// The item rows are this modifier's, the others are the plan of Terraform with UserConfigChanges,
// IPFilterPlanModifier and keepConfigured. "Remote" is what the API keeps.
// SDKv2 stored zero, i.e., "", 0, false or [], or the API default for an unset field of an item: the plan keeps it
// to avoid a diff, and an update sends it, which the API may reject, e.g., 0 below a minimum.
// Any other removed field is unknown, not null: the API might set a default.
// A list item gets the state at its index. A set item gets the first state item with its known configured scalars,
// preferably without a removed one that isn't unset; nested collections don't count. With an unknown scalar, it might get
// any state item at apply, or none, so its removed fields are unknown.
// The nested plan modifiers can't do it: the framework matches the set items of the config, plan and state by index.
// A read keeps the unset fields of a set item, but drops them from a list item, see keepSetValues.
// The schema is the internal one of the resource, the path names the list in it, e.g., "pg_user_config", "ip_filter_object".
func UserConfigItemsPlanModifier(schema func() *Schema, path ...string) interface {
	planmodifier.List
	planmodifier.Set
} {
	return userConfigItemsPlanModifier{schema: sync.OnceValue(func() *Schema {
		s := schema()
		for _, k := range path {
			s = s.property(k)
			if s != nil && s.IsObject {
				s = s.Items
			}
		}
		return s
	})}
}

type userConfigItemsPlanModifier struct {
	schema func() *Schema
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
	v, diags := planItem(ctx, m.schema(), req.ConfigValue, req.StateValue)
	rsp.Diagnostics.Append(diags...)
	if l, ok := v.(basetypes.ListValue); ok && !rsp.Diagnostics.HasError() {
		rsp.PlanValue = l
	}
}

func (m userConfigItemsPlanModifier) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, rsp *planmodifier.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v, diags := planItem(ctx, m.schema(), req.ConfigValue, req.StateValue)
	rsp.Diagnostics.Append(diags...)
	if s, ok := v.(basetypes.SetValue); ok && !rsp.Diagnostics.HasError() {
		rsp.PlanValue = s
	}
}

// planItem plans a config value of a list item with its state and internal schema, see UserConfigItemsPlanModifier.
// The state is nil or null for a new item, and unknown for a set item that can't be matched until apply.
func planItem(ctx context.Context, sch *Schema, config, state attr.Value) (attr.Value, diag.Diagnostics) {
	if config.IsNull() || config.IsUnknown() {
		return config, nil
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

			p := sch.property(k)
			switch {
			case !v.IsNull():
				var d diag.Diagnostics
				attrs[k], d = planItem(ctx, p, v, st)
				diags.Append(d...)
			case st == nil || st.IsNull() || block:
			case p == nil || !p.Computed:
				// Terraform rejects a plan of a non-computed field other than its config
			case isUnsetValue(p, st):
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
				st = states[i]
			}
			var d diag.Diagnostics
			items[i], d = planItem(ctx, sch.items(), v, st)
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

		items := make([]attr.Value, len(c.Elements()))
		for i, v := range c.Elements() {
			var st attr.Value
			if unknownState {
				st = unknownOf(ctx, v)
			}

			// A state item with the known configured scalars of the item, preferably without a removed non-zero one,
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
					case sa != nil && !sa.IsNull() && !isUnsetValue(sch.items().property(k), sa):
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
			items[i], d = planItem(ctx, sch.items(), v, st)
			diags.Append(d...)
		}
		v, d := types.SetValue(c.ElementType(ctx), items)
		diags.Append(d...)
		return v, diags
	}
	return config, nil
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
