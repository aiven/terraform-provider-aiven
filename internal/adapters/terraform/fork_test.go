package terraform_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	grafanatf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/grafana/tf"
	pgtf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/pg/tf"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// An import of a service without a fork source leaves its fork options null.
// Configuring the empty strings SDKv2 stored must neither replace nor power on the service.
func TestEmptyForkOptions(t *testing.T) {
	t.Parallel()

	null, empty := types.StringNull(), types.StringValue("")
	source := types.StringValue("parent")
	for _, svc := range []struct {
		resource terraform.ResourceOptions
		block    string
		keys     []string
	}{
		{pgtf.ResourceOptions, "pg_user_config", []string{
			"service_to_fork_from", "project_to_fork_from", "pg_service_to_fork_from", "recovery_target_time",
		}},
		{grafanatf.ResourceOptions, "grafana_user_config", []string{"service_to_fork_from", "project_to_fork_from"}},
	} {
		attrs := svc.resource.Schema(t.Context()).Blocks[svc.block].(schema.ListNestedBlock).NestedObject.Attributes
		for _, k := range svc.keys {
			t.Run(svc.block+"/"+k, func(t *testing.T) {
				for _, tc := range []struct {
					state, config types.String
					replace       bool
				}{
					{null, empty, false},
					{empty, empty, false},
					{source, null, false},
					{null, source, true},
					{null, types.StringUnknown(), true},
					{source, empty, true},
					{source, types.StringValue("different"), true},
				} {
					req := planmodifier.StringRequest{ConfigValue: tc.config, StateValue: tc.state, PlanValue: tc.config}
					if tc.config.IsNull() {
						req.PlanValue = types.StringUnknown()
					}
					req.State.Raw = tftypes.NewValue(tftypes.String, "existing")
					req.Plan.Raw = req.State.Raw
					var replace bool
					for _, mod := range attrs[k].(schema.StringAttribute).PlanModifiers {
						rsp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
						mod.PlanModifyString(t.Context(), req, rsp)
						require.False(t, rsp.Diagnostics.HasError())
						replace = replace || rsp.RequiresReplace
						req.PlanValue = rsp.PlanValue
					}
					assert.Equal(t, tc.replace, replace, "%s -> %s", tc.state, tc.config)
					if tc.config.IsNull() {
						assert.Equal(t, tc.state, req.PlanValue)
					} else {
						assert.Equal(t, tc.config, req.PlanValue)
					}
				}

				block := []any{map[string]any{k: ""}}
				config := map[string]any{svc.block: block}
				d, err := svc.resource.NewData(
					protocore.WithConfig(config, config),
					protocore.WithState(map[string]any{"id": "project/example", svc.block: []any{}}),
					protocore.WithPlan(map[string]any{"id": "project/example", svc.block: block}),
				)
				require.NoError(t, err)
				assert.Empty(t, d.UserConfigChanges(svc.block))
				require.ErrorIs(t, d.Expand(new(map[string]any)), protocore.ErrNoChanges)
			})
		}
	}
}

// Removing a whole user config block hides even a real fork source from state.
// The last read can still confirm it when a block is added back.
func TestReaddForkOptions(t *testing.T) {
	t.Parallel()

	const key = "service_to_fork_from"
	for _, svc := range []struct {
		resource terraform.ResourceOptions
		block    string
	}{
		{pgtf.ResourceOptions, "pg_user_config"},
		{grafanatf.ResourceOptions, "grafana_user_config"},
	} {
		t.Run(svc.block, func(t *testing.T) {
			attrs := svc.resource.Schema(t.Context()).Blocks[svc.block].(schema.ListNestedBlock).NestedObject.Attributes
			d, err := svc.resource.NewData(protocore.WithState(map[string]any{"id": "project/example"}))
			require.NoError(t, err)
			private := protocore.PrivateValues{}
			ctx := protocore.WithPrivateState(t.Context(), private)
			remember := modifiers.RememberServiceFork(ctx)
			require.NoError(t, remember(d, map[string]any{"user_config": map[string]any{key: "parent", "backup_hour": 3}}))
			require.JSONEq(t, `{"service_to_fork_from":"parent"}`, string(private["service_fork_options"]))
			for _, name := range []string{"parent", "different", ""} {
				req := planmodifier.StringRequest{ConfigValue: types.StringValue(name), PlanValue: types.StringValue(name), StateValue: types.StringNull()}
				req.State.Raw = tftypes.NewValue(tftypes.String, "existing")
				req.Plan.Raw = req.State.Raw
				rsp := &planmodifier.StringResponse{PlanValue: req.PlanValue}
				for _, mod := range attrs[key].(schema.StringAttribute).PlanModifiers {
					mod.PlanModifyString(ctx, req, rsp)
					require.False(t, rsp.Diagnostics.HasError())
				}
				assert.Equal(t, name != "parent", rsp.RequiresReplace, "parent -> %q", name)
			}
			require.NoError(t, remember(d, map[string]any{"user_config": map[string]any{}}))
			require.Empty(t, private["service_fork_options"])
		})
	}
}
