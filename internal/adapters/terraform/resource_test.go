package terraform

import (
	"context"
	"fmt"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

func TestResourceAdapterMetadataMutableIdentity(t *testing.T) {
	a := &resourceAdapter{resource: ResourceOptions{
		Resource: &protocore.Resource{
			TypeName: "aiven_test",
		},
		MutableIdentity: true,
	}}
	var rsp resource.MetadataResponse
	a.Metadata(t.Context(), resource.MetadataRequest{}, &rsp)
	require.Equal(t, "aiven_test", rsp.TypeName)
	require.True(t, rsp.ResourceBehavior.MutableIdentity)
}

func TestResourceIdentitySchema(t *testing.T) {
	noop := func(context.Context, avngen.Client, protocore.ResourceData) error { return nil }
	r := NewResource(ResourceOptions{
		Resource: &protocore.Resource{
			Schema: &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
				"project": {Type: protocore.SchemaTypeString},
				"id":      {Type: protocore.SchemaTypeString},
				"region":  {Type: protocore.SchemaTypeString},
			}},
			IdentityFields:         []string{"project", "id", "region"},
			IdentityFieldsOptional: []string{"region"},
			Create:                 noop,
			Read:                   noop,
		},
	})
	withIdentity, ok := r.(resource.ResourceWithIdentity)
	require.True(t, ok)
	var rsp resource.IdentitySchemaResponse
	withIdentity.IdentitySchema(t.Context(), resource.IdentitySchemaRequest{}, &rsp)
	require.True(t, rsp.IdentitySchema.Attributes["project"].IsRequiredForImport())
	require.True(t, rsp.IdentitySchema.Attributes["id"].IsRequiredForImport())
	require.True(t, rsp.IdentitySchema.Attributes["region"].IsOptionalForImport())
	require.False(t, rsp.IdentitySchema.Attributes["region"].IsRequiredForImport())
}

func TestResourceAdapterModifyPlanRequiresReplace(t *testing.T) {
	schema := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":       {Type: protocore.SchemaTypeString, Computed: true},
			"source":   {Type: protocore.SchemaTypeString},
			"checksum": {Type: protocore.SchemaTypeString, Computed: true},
			"timeouts": {
				Type:       protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{"read": {Type: protocore.SchemaTypeString}},
			},
		},
	}

	tests := []struct {
		name    string
		replace []string
		want    []string
	}{
		{name: "marks a known attribute", replace: []string{"checksum"}, want: []string{"checksum"}},
		{name: "marks an attribute once", replace: []string{"checksum", "checksum"}, want: []string{"checksum"}},
		{name: "marks nothing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := toTFValue(schema, map[string]any{"id": "foo", "source": "app.jar", "checksum": "old"})
			require.NoError(t, err)

			// Not configured: Terraform may plan before Configure.
			a := NewResource(ResourceOptions{
				Resource: &protocore.Resource{
					TypeName:       "aiven_test",
					Schema:         schema,
					IdentityFields: []string{"id"},
					Create:         func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
					Read:           func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
					ModifyPlan: func(ctx context.Context, _ avngen.Client, d protocore.PlanData) error {
						if _, ok := ctx.Deadline(); !ok {
							return fmt.Errorf("ModifyPlan runs without the read timeout")
						}
						d.RequiresReplace(tt.replace...)
						return d.Set("checksum", "new")
					},
				},
			}).(resource.ResourceWithModifyPlan)

			req := resource.ModifyPlanRequest{
				Plan:   tfsdk.Plan{Raw: raw},
				State:  tfsdk.State{Raw: raw},
				Config: tfsdk.Config{Raw: raw},
			}
			rsp := resource.ModifyPlanResponse{Plan: tfsdk.Plan{Raw: raw}}

			a.ModifyPlan(t.Context(), req, &rsp)

			require.False(t, rsp.Diagnostics.HasError())

			plan, err := fromTFValue(schema, rsp.Plan.Raw, false)
			require.NoError(t, err)
			require.Equal(t, "new", plan["checksum"])

			require.Len(t, rsp.RequiresReplace, len(tt.want))
			for i, key := range tt.want {
				require.Equal(t, path.Root(key), rsp.RequiresReplace[i])
			}
		})
	}
}

func conflictResourceSchema() *protocore.Schema {
	return &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":      {Type: protocore.SchemaTypeString, Computed: true},
			"project": {Type: protocore.SchemaTypeString},
			"name":    {Type: protocore.SchemaTypeString},
			"timeouts": {
				Type: protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{
					"create": {Type: protocore.SchemaTypeString},
					"delete": {Type: protocore.SchemaTypeString},
				},
			},
		},
	}
}

func TestNewResourceInvalidOptions(t *testing.T) {
	t.Parallel()

	noop := func(context.Context, avngen.Client, protocore.ResourceData) error { return nil }
	for _, tt := range []struct {
		name    string
		options ResourceOptions
		// bare leaves Create and Read unset.
		bare bool
		want string
	}{
		{
			name: "no Create",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					Read: noop,
				},
			},
			bare: true,
			want: "aiven_test: Create is required",
		},
		{
			name: "no Read",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					Create: noop,
				},
			},
			bare: true,
			want: "aiven_test: Read is required",
		},
		{
			name: "delete state without Delete",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					DeleteState: &protocore.DeleteStateOptions{},
				},
			},
			want: "aiven_test: DeleteState requires Delete",
		},
		{
			name: "failed values without desired values",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					RefreshState: &protocore.RefreshStateOptions{Attribute: "state", Failed: []string{"ERROR"}},
				},
			},
			want: `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name: "empty desired values",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					RefreshState: &protocore.RefreshStateOptions{Attribute: "state", Desired: []string{}},
				},
			},
			want: `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name: "refresh attribute without desired values",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					RefreshState: &protocore.RefreshStateOptions{Attribute: "state"},
				},
			},
			want: `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name: "refresh desired values without attribute",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					RefreshState: &protocore.RefreshStateOptions{Desired: []string{"ACTIVE"}},
				},
			},
			want: "aiven_test: refresh state condition has no attribute",
		},
		{
			name: "delete desired values without attribute",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					Delete:      noop,
					DeleteState: &protocore.DeleteStateOptions{Desired: []string{"DELETED"}},
				},
			},
			want: "aiven_test: delete state condition has no attribute",
		},
		{
			name: "conflict options without conflict mode",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					AlreadyExists: protocore.AlreadyExistsAdopt,
					Conflict:      &protocore.ConflictOptions{},
				},
			},
			want: "aiven_test: Conflict is set if and only if AlreadyExists is AlreadyExistsConflict",
		},
		{
			name: "conflict mode without conflict options",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					AlreadyExists: protocore.AlreadyExistsConflict,
				},
			},
			want: "aiven_test: Conflict is set if and only if AlreadyExists is AlreadyExistsConflict",
		},
		{
			name: "adopt without refresh state",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					AlreadyExists: protocore.AlreadyExistsAdopt,
				},
			},
			want: "aiven_test: AlreadyExists requires RefreshState",
		},
		{
			name: "conflict without refresh state",
			options: ResourceOptions{
				Resource: &protocore.Resource{
					AlreadyExists: protocore.AlreadyExistsConflict,
					Conflict:      &protocore.ConflictOptions{},
				},
			},
			want: "aiven_test: AlreadyExists requires RefreshState",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.options.TypeName = "aiven_test"
			tt.options.Resource.Schema = &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
				"id":    {Type: protocore.SchemaTypeString},
				"state": {Type: protocore.SchemaTypeString},
			}}
			if !tt.bare {
				tt.options.Create, tt.options.Read = noop, noop
			}
			require.PanicsWithValue(t, tt.want, func() { NewResource(tt.options) })
		})
	}
}

func TestResourceAdapterImportStateCustom(t *testing.T) {
	t.Parallel()

	noop := func(context.Context, avngen.Client, protocore.ResourceData) error { return nil }
	called := false
	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test",
				Schema:         conflictResourceSchema(),
				IdentityFields: []string{"project", "name"},
				Create:         noop,
				Read:           noop,
			},
			ImportState: func(_ context.Context, _ avngen.Client, req resource.ImportStateRequest, rsp *resource.ImportStateResponse) {
				called = true
				rsp.Diagnostics.AddWarning("custom import", req.ID)
			},
		},
	}

	var rsp resource.ImportStateResponse
	a.ImportState(t.Context(), resource.ImportStateRequest{ID: "not-a-valid-default-id"}, &rsp)

	require.True(t, called)
	require.False(t, rsp.Diagnostics.HasError())
	require.Equal(t, "custom import", rsp.Diagnostics.Warnings()[0].Summary())
	require.Equal(t, "not-a-valid-default-id", rsp.Diagnostics.Warnings()[0].Detail())
}

func TestResourceAdapterImportStateInvalidID(t *testing.T) {
	t.Parallel()

	noop := func(context.Context, avngen.Client, protocore.ResourceData) error { return nil }
	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test",
				Schema:         conflictResourceSchema(),
				IdentityFields: []string{"project", "name"},
				Create:         noop,
				Read:           noop,
			},
		},
	}

	var rsp resource.ImportStateResponse
	a.ImportState(t.Context(), resource.ImportStateRequest{ID: "only-one-part"}, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	want := schemautil.BuildResourceID("project", "name")
	require.Equal(t, "Unexpected Read Identifier", rsp.Diagnostics.Errors()[0].Summary())
	require.Equal(
		t,
		fmt.Sprintf(`Expected import identifier with format: %q. Got: %q`, want, "only-one-part"),
		rsp.Diagnostics.Errors()[0].Detail(),
	)
}
