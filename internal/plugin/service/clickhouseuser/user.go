package clickhouseuser

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func expandModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		if v, ok := d.GetOk("password_wo"); ok {
			// Sets Write-only password to the password field in the API request
			dto["password"] = v
		}
		return nil
	}
}

func flattenModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		if _, ok := d.Schema().Properties["password_wo_version"]; ok && d.Get("password_wo_version").(int) != 0 {
			// Clear password from state when using write-only password.
			delete(dto, "password")
		}

		return nil
	}
}
