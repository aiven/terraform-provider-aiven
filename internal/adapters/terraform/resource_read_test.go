package terraform

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceAdapterReadKeepsStateWhenCanceled(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	raw, err := toTFValue(schema, map[string]any{"id": "p1/db", "project": "p1", "name": "db"})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := &resourceAdapter{resource: ResourceOptions{
		Resource: &protocore.Resource{
			Schema:        schema,
			RemoveMissing: true,
			Create:        func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
			Read: func(context.Context, avngen.Client, protocore.ResourceData) error {
				cancel()
				return fmt.Errorf("%w: %w", context.Canceled, avngen.Error{Status: http.StatusNotFound})
			},
		},
	}}
	a.hub = protocore.New(nil, &protocore.Cache{})
	rsp := resource.ReadResponse{State: tfsdk.State{Raw: raw}}
	a.Read(ctx, resource.ReadRequest{State: tfsdk.State{Raw: raw}}, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	require.False(t, rsp.State.Raw.IsNull(), "a canceled Read must not remove the resource")
}
