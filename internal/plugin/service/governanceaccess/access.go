package governanceaccess

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	// All access settings require replacement. Only timeouts change in place.
	Resource.Update = func(context.Context, avngen.Client, protocore.ResourceData) error {
		return protocore.ErrNoChanges
	}
}
