package pguser

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	// Retries the post-apply Read while it returns the previous `pg_allow_replication`.
	ResourceOptions.RefreshState.Check = func(d protocore.ResourceData) error {
		if err := serviceuser.PasswordIsReady(d); err != nil {
			return err
		}
		want, ok := d.GetConfigOk("pg_allow_replication")
		if got := d.Get("pg_allow_replication"); ok && got != want {
			return fmt.Errorf("%w: `pg_allow_replication` is %v, want %v", protocore.ErrRefreshStateDesired, got, want)
		}
		return nil
	}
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
