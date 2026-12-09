package opensearchuser

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	ResourceOptions.RefreshState.Check = serviceuser.PasswordIsReady
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Create(ctx, client, d)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Update(ctx, client, d)
}

func flattenModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return serviceuser.PasswordFlatten
}
