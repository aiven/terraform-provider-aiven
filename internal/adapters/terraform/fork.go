package terraform

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
)

// ForkOptionRequiresReplace treats an unset fork option as the empty string SDKv2 stored.
// An import or a newly added user config block can leave the prior value null.
func ForkOptionRequiresReplace(key string) planmodifier.String {
	const desc = "Changing a configured fork option requires replacing the service."
	return stringplanmodifier.RequiresReplaceIf(func(ctx context.Context, req planmodifier.StringRequest, rsp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		if req.ConfigValue.IsNull() {
			return
		}
		if req.StateValue.IsNull() {
			value, err := modifiers.ServiceForkOption(withPrivate(ctx, req.Private), key)
			if err != nil {
				rsp.Diagnostics.AddError("Cannot read the service fork options", err.Error())
				return
			}
			rsp.RequiresReplace = !req.PlanValue.Equal(types.StringValue(value))
			return
		}
		rsp.RequiresReplace = true
	}, desc, desc)
}
