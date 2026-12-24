package terraform

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestUserConfigDocRowsItemDrift(t *testing.T) {
	ctx := context.Background()
	itemType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"network":     types.StringType,
		"description": types.StringType,
	}}
	item := func(attrs map[string]attr.Value) attr.Value {
		all := map[string]attr.Value{
			"network":     types.StringNull(),
			"description": types.StringNull(),
		}
		for k, v := range attrs {
			all[k] = v
		}
		return types.ObjectValueMust(itemType.AttrTypes, all)
	}
	modifier := UserConfigItemsPlanModifier(func() *protocore.Schema {
		items := &protocore.Schema{
			Type: protocore.SchemaTypeList,
			Items: &protocore.Schema{
				Type: protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{
					"network":     {Type: protocore.SchemaTypeString},
					"description": {Type: protocore.SchemaTypeString},
				},
			},
		}
		return &protocore.Schema{
			Type:       protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{"items": items},
		}
	})
	itemsPath := path.Root("items")

	t.Run("I12: removed configured field plans unknown after outside change", func(t *testing.T) {
		cfg := item(map[string]attr.Value{
			"network":     types.StringValue("10.0.0.0/8"),
			"description": types.StringNull(),
		})
		config := types.ListValueMust(itemType, []attr.Value{cfg})
		state := types.ListValueMust(itemType, []attr.Value{item(map[string]attr.Value{
			"network":     types.StringValue("10.0.0.0/8"),
			"description": types.StringValue("remote"),
		})})
		want := types.ListValueMust(itemType, []attr.Value{item(map[string]attr.Value{
			"network":     types.StringValue("10.0.0.0/8"),
			"description": types.StringUnknown(),
		})})
		req := planmodifier.ListRequest{Path: itemsPath, ConfigValue: config, PlanValue: config, StateValue: state}
		rsp := &planmodifier.ListResponse{PlanValue: req.PlanValue}
		modifier.PlanModifyList(ctx, req, rsp)
		require.False(t, rsp.Diagnostics.HasError())
		require.Equal(t, want, rsp.PlanValue)
	})

	// The read kept the outside value in the set item, see the I14 read case in the modifiers package.
	t.Run("I14: set item with the outside value plans unknown", func(t *testing.T) {
		network := types.StringValue("10.0.0.0/8")
		config := types.SetValueMust(itemType, []attr.Value{item(map[string]attr.Value{"network": network})})
		state := types.SetValueMust(itemType, []attr.Value{item(map[string]attr.Value{
			"network":     network,
			"description": types.StringValue("remote"),
		})})
		req := planmodifier.SetRequest{Path: itemsPath, ConfigValue: config, PlanValue: config, StateValue: state}
		rsp := &planmodifier.SetResponse{PlanValue: req.PlanValue}
		modifier.PlanModifySet(ctx, req, rsp)
		require.False(t, rsp.Diagnostics.HasError())
		require.True(t, rsp.PlanValue.Elements()[0].(types.Object).Attributes()["description"].IsUnknown())
	})
}
