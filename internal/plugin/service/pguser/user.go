package pguser

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	Resource.RefreshStateCheck = serviceuser.PasswordIsReady
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Create(ctx, client, d)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return serviceuser.Update(ctx, client, d)
}

func flattenModifier(_ context.Context, _ avngen.Client) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		// Compare before Flatten overwrites the plan. The raw config may
		// contain an edit that ignore_changes kept out of the request.
		const key = "pg_allow_replication"
		if _, configured := d.GetConfigOk(key); d.HasPlan() && configured {
			got, present := dto[key]
			if want, ok := d.GetOk(key); ok && present && got != want {
				return fmt.Errorf("%w: `pg_allow_replication` is %v, want %v", protocore.ErrRefreshStateDesired, got, want)
			}
		}
		return serviceuser.PasswordFlatten(d, dto)
	}
}
