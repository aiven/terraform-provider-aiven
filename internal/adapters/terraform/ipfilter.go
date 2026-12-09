package terraform

import (
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// IPFilterPlanModifier plans an IP filter removed from the config as SDKv2 did:
// a default list or null keeps the state value, any other is cleared, which sends "ip_filter": [].
// Skipped on create, when the config sets the field, or another of protocore.IPFilterOptions replaces a state value.
// The state value is kept when the other option has the same CIDRs.
func IPFilterPlanModifier() planmodifier.Set {
	return ipFilterPlanModifier{}
}

type ipFilterPlanModifier struct{}

func (ipFilterPlanModifier) Description(context.Context) string {
	return "Clears the IP filter removed from the config, unless the state has a default list or none."
}

func (m ipFilterPlanModifier) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (ipFilterPlanModifier) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, rsp *planmodifier.SetResponse) {
	if !req.ConfigValue.IsNull() || req.State.Raw.IsNull() {
		return
	}

	// The read sets only the options in the plan or the state, e.g., not ip_filter_string for ip_filter
	if req.StateValue.IsNull() {
		rsp.PlanValue = req.StateValue
		return
	}

	var parent types.Object
	rsp.Diagnostics.Append(req.Config.GetAttribute(ctx, req.Path.ParentPath(), &parent)...)
	if rsp.Diagnostics.HasError() {
		return
	}

	// SDKv2 stored the API value in every option: unknown would update a service the configured option doesn't change
	name := req.Path.Steps()[len(req.Path.Steps())-1].String()
	for k, v := range parent.Attributes() {
		if k != name && slices.Contains(protocore.IPFilterOptions, k) && isSetValue(v) {
			if sameNetworks(v, req.StateValue) {
				rsp.PlanValue = req.StateValue
			}
			return
		}
	}

	list := make([]any, 0, len(req.StateValue.Elements()))
	for _, v := range req.StateValue.Elements() {
		if s, ok := v.(types.String); ok {
			list = append(list, s.ValueString())
		}
	}
	if len(list) > 0 && !protocore.IsDefaultIPFilter(list) {
		rsp.PlanValue = types.SetValueMust(req.StateValue.ElementType(ctx), []attr.Value{})
		return
	}
	rsp.PlanValue = req.StateValue
}

// sameNetworks tells if the option has the CIDRs of the state, e.g., ip_filter_object {network = "10.0.0.0/8"} for ["10.0.0.0/8"].
func sameNetworks(option attr.Value, state types.Set) bool {
	if option.IsUnknown() {
		return false
	}

	var items []attr.Value
	switch c := option.(type) {
	case basetypes.SetValue:
		items = c.Elements()
	case basetypes.ListValue:
		items = c.Elements()
	default:
		return false
	}

	got := make([]string, 0, len(items))
	for _, v := range items {
		if o, ok := v.(basetypes.ObjectValue); ok {
			v = o.Attributes()["network"]
		}
		s, ok := v.(types.String)
		if !ok || s.IsNull() || s.IsUnknown() {
			return false
		}
		got = append(got, s.ValueString())
	}

	want := make([]string, 0, len(state.Elements()))
	for _, v := range state.Elements() {
		s, ok := v.(types.String)
		if !ok {
			return false
		}
		want = append(want, s.ValueString())
	}
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(slices.Compact(got), slices.Compact(want))
}

// isSetValue tells if the config sets a value: unknown, or a collection with items.
func isSetValue(v attr.Value) bool {
	switch {
	case v.IsNull():
		return false
	case v.IsUnknown():
		return true
	}

	switch c := v.(type) {
	case basetypes.SetValue:
		return len(c.Elements()) > 0
	case basetypes.ListValue:
		return len(c.Elements()) > 0
	}
	return true
}
