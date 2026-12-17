package valkeyuser

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	Resource.RefreshStateCheck = serviceuser.PasswordIsReady
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Create(ctx, client, d, expandModifier(ctx, client))
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Update(ctx, client, d, expandModifier(ctx, client))
}

// Only send the ACLs that changed. Keep an explicit empty list when clearing one.
func expandModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(forceACLSlices, func(d protocore.ResourceData, dto map[string]any) error {
		if d.IsNewResource() {
			return nil
		}
		for key, sch := range d.Schema().Properties {
			if sch.HoistedFrom == serviceuser.AccessControlField && !d.HasChange(key) {
				delete(dto, key)
			}
		}
		return nil
	})
}

// flattenModifier sets the ACLs the API omits to [].
// Otherwise an ACL dropped in Aiven would keep its stale value instead of drifting.
// Flatten lifts them out of access_control beforehand.
func flattenModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(forceACLSlices, serviceuser.PasswordFlatten)
}

// forceACLSlices applies forceSlice to the list ACLs hoisted from access_control.
// On create the defaults for omitted lists can differ from explicit empty lists.
func forceACLSlices(d protocore.ResourceData, dto map[string]any) error {
	for key, sch := range d.Schema().Properties {
		isList := sch.Type == protocore.SchemaTypeList || sch.Type == protocore.SchemaTypeSet
		if isList && sch.HoistedFrom == serviceuser.AccessControlField {
			dto[key] = forceSlice(dto[key])
		}
	}
	return nil
}

// forceSlice ensures that the value is a non-nil empty slice, not null.
func forceSlice(v any) []any {
	s, ok := v.([]any)
	if !ok || len(s) == 0 {
		return make([]any, 0)
	}
	return s
}
