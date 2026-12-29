package mysqluser

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Create(ctx, client, d)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Update(ctx, client, d)
}

// flattenModifier keeps the planned authentication value, then runs the shared
// password reconciliation.
func flattenModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(flattenAuthentication, serviceuser.PasswordFlatten)
}

func flattenAuthentication(d protocore.ResourceData, dto map[string]any) error {
	// authentication: use plan value if known, otherwise let the API value through.
	if v := d.Get("authentication").(string); v != "" {
		dto["authentication"] = v
	}
	return nil
}
