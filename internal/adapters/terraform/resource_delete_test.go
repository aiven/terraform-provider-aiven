package terraform

import (
	"context"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceAdapterDeleteReleasesConflictName(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	statePlan := map[string]any{"project": "p1", "name": "db1", "id": "p1/db1"}
	raw, err := toTFValue(schema, statePlan)
	require.NoError(t, err)

	createPlan := map[string]any{"project": "p1", "name": "db1"}
	createRaw, err := toTFValue(schema, createPlan)
	require.NoError(t, err)

	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test_conflict_delete",
				Schema:         schema,
				IdentityFields: []string{"project", "name"},
				AlreadyExists:  protocore.AlreadyExistsConflict,
				RefreshState:   &protocore.RefreshStateOptions{},
				Conflict: &protocore.ConflictOptions{
					Parent: []string{"project"},
					Keys:   []string{"name"},
					Load: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
						return func(protocore.ResourceData) bool { return false }, nil
					},
				},
				Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
					return d.SetID("p1", "db1")
				},
				Delete: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
					return nil
				},
				Read: func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
			},
		},
	}
	a.hub = protocore.New(nil, &protocore.Cache{})

	createReq := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: createRaw},
		Config: tfsdk.Config{Raw: createRaw},
	}
	createRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), createReq, &createRsp)
	require.False(t, createRsp.Diagnostics.HasError())

	conflictReq := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: createRaw},
		Config: tfsdk.Config{Raw: createRaw},
	}
	conflictRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), conflictReq, &conflictRsp)
	require.True(t, conflictRsp.Diagnostics.HasError())

	deleteReq := resource.DeleteRequest{State: tfsdk.State{Raw: raw}}
	deleteRsp := resource.DeleteResponse{}
	a.Delete(t.Context(), deleteReq, &deleteRsp)
	require.False(t, deleteRsp.Diagnostics.HasError())

	reclaimRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), conflictReq, &reclaimRsp)
	require.False(t, reclaimRsp.Diagnostics.HasError())
}

func TestResourceAdapterDeleteHubError(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	raw, err := toTFValue(schema, map[string]any{"project": "p1", "name": "db1", "id": "p1/db1"})
	require.NoError(t, err)

	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				Schema:         schema,
				IdentityFields: []string{"project", "name"},
				Create:         func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
				Read:           func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
				Delete: func(context.Context, avngen.Client, protocore.ResourceData) error {
					return avngen.Error{Status: http.StatusInternalServerError, Message: "boom"}
				},
			},
		},
	}
	a.hub = protocore.New(nil, new(protocore.Cache))

	var rsp resource.DeleteResponse
	a.Delete(t.Context(), resource.DeleteRequest{State: tfsdk.State{Raw: raw}}, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	require.Equal(t, "failed to delete resource", rsp.Diagnostics.Errors()[0].Summary())
	require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), "boom")
}
