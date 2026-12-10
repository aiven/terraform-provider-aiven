package serviceintegrationendpoint

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type operation = func(context.Context, avngen.Client, protocore.ResourceData) error

func init() {
	Resource.Read = notFound(Resource.Read)
	Resource.Delete = notFound(Resource.Delete)
	DataSource.Read = notFound(DataSource.Read)
}

// notFound returns protocore.ErrNotFound for a missing endpoint: the API responds with 400, not 404.
func notFound(op operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		err := op(ctx, client, d)
		var e avngen.Error
		if errors.As(err, &e) && e.Status == http.StatusBadRequest && strings.Contains(e.Message, "does not exist") {
			return fmt.Errorf("%w: %w", protocore.ErrNotFound, err)
		}
		return err
	}
}
