package terraform

import (
	"context"
	"slices"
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
// An update replaces a list, so a field removed from an item resets, unlike an option removed from an object:
// a removed field is unknown, unless the state has it unset, and an item gets the state item it replaces.
// The nested plan modifiers can't do it: the framework matches the set items of the config, plan and state by index.
// See the I rows of internal/protocore/PLAN.md.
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
	v, diags := planItem(ctx, req.ConfigValue, req.StateValue, m.schemaAt(req.Path), false)
	rsp.Diagnostics.Append(diags...)
	if l, ok := v.(basetypes.ListValue); ok && !rsp.Diagnostics.HasError() {
		rsp.PlanValue = l
	}
}

func (m userConfigItemsPlanModifier) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, rsp *planmodifier.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	v, diags := planItem(ctx, req.ConfigValue, req.StateValue, m.schemaAt(req.Path), false)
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
// With replaced, the item differs from its state, so an unset field is kept only if leaving it out wouldn't change it.
func planItem(ctx context.Context, config, state attr.Value, sch *protocore.Schema, replaced bool) (attr.Value, diag.Diagnostics) {
	if config.IsNull() || config.IsUnknown() {
		return config, nil
	}
	if sch == nil {
		sch = new(protocore.Schema)
	}

	unknownState := state != nil && state.IsUnknown()
	var diags diag.Diagnostics

	// The update sends a changed item without its unknown fields, and an unchanged one as its state.
	// Each item decides for itself: a changed one doesn't change its siblings.
	planElem := func(v, st attr.Value) attr.Value {
		p, d := planItem(ctx, v, st, sch.Items, false)
		if !d.HasError() && !p.Equal(st) {
			p, d = planItem(ctx, v, st, sch.Items, true)
		}
		diags.Append(d...)
		return p
	}
	switch c := config.(type) {
	case basetypes.ObjectValue:
		s, _ := state.(basetypes.ObjectValue)
		attrs, stateAttrs := c.Attributes(), s.Attributes()
		for k, v := range attrs {
			st := stateAttrs[k]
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
				attrs[k], d = planItem(ctx, v, st, sch.Properties[k], replaced)
				diags.Append(d...)
			case st == nil || st.IsNull() || block:
			case isUnset(sch.Properties[k], st) && !(replaced && overridesDefault(sch.Properties[k], st)):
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

		stateAttrs := attributesOf(states)
		matched := make([]bool, len(states))
		items := make([]attr.Value, len(c.Elements()))
		for i, v := range c.Elements() {
			st := unknownOf(ctx, v)
			if !unknownState {
				st = listItemState(ctx, v, states, stateAttrs, matched, i, sch.Items)
			}
			items[i] = planElem(v, st)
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

		stateAttrs := attributesOf(states)
		items := make([]attr.Value, len(c.Elements()))
		for i, v := range c.Elements() {
			var st attr.Value
			if unknownState {
				st = unknownOf(ctx, v)
			}

			// A state item with the known configured scalars of the item, preferably without a removed field, see isUnset,
			// e.g., {network = "10.0.0.0/8"} gets {"10.0.0.0/8", null} rather than {"10.0.0.0/8", "office"}
			o, _ := v.(basetypes.ObjectValue)
			attrs := o.Attributes()
			var first attr.Value
			for j, s := range states {
				match, unknown, removed := true, false, false
				for k, a := range attrs {
					switch a.(type) {
					case basetypes.ObjectValue, basetypes.ListValue, basetypes.SetValue, basetypes.MapValue:
						continue
					}
					sa := stateAttrs[j][k]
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

			items[i] = planElem(v, st)
		}
		v, d := types.SetValue(c.ElementType(ctx), items)
		diags.Append(d...)
		return v, diags
	}
	return config, nil
}

// listItemState returns the first state item not matched yet with the required scalars of the item at i,
// e.g., a Kafka table's name, or the state at i for items without them.
// An item without a match, e.g., a renamed table, is new. An unknown required scalar might match any item.
func listItemState(ctx context.Context, config attr.Value, states []attr.Value, stateAttrs []map[string]attr.Value, matched []bool, i int, sch *protocore.Schema) attr.Value {
	var slot attr.Value
	if i < len(states) {
		slot = states[i]
	}
	item, ok := config.(basetypes.ObjectValue)
	if !ok || sch == nil {
		return slot
	}

	attrs := item.Attributes()
	var required []string
	for name, value := range attrs {
		if p := sch.Properties[name]; p != nil && p.Required && p.Type.IsPrimitive() {
			if value.IsUnknown() && slices.Contains(matched, false) {
				return unknownOf(ctx, config)
			}
			if value.IsUnknown() {
				return nil
			}
			required = append(required, name)
		}
	}
	if len(required) == 0 {
		return slot
	}

	for j, s := range states {
		differs := func(name string) bool {
			return !attrs[name].Equal(stateAttrs[j][name])
		}
		if !matched[j] && !slices.ContainsFunc(required, differs) {
			matched[j] = true
			return s
		}
	}

	return nil
}

// attributesOf returns the attributes of each item, empty for a null or unknown one.
// ObjectValue.Attributes copies them on every call, which is slow when each config item is compared with each state item.
func attributesOf(items []attr.Value) []map[string]attr.Value {
	result := make([]map[string]attr.Value, len(items))
	for i, v := range items {
		o, _ := v.(basetypes.ObjectValue)
		result[i] = o.Attributes()
	}
	return result
}

// isUnset tells if the state value of an item field is one an update without the field leaves:
// zero, or the API default, e.g., auto_offset_reset = "earliest". SDKv2 stored either for an unset field.
func isUnset(sch *protocore.Schema, v attr.Value) bool {
	return isZeroValue(v) || isDefault(sch, v)
}

// overridesDefault tells if v is a zero that an update would send in place of a different API default.
func overridesDefault(sch *protocore.Schema, v attr.Value) bool {
	return sch != nil && sch.Default != nil && isZeroValue(v) && !isDefault(sch, v)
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
