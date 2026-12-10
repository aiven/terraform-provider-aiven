package terraform

import (
	"context"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceAdapterMetadataMutableIdentity(t *testing.T) {
	a := &resourceAdapter{resource: ResourceOptions{TypeName: "aiven_test", MutableIdentity: true}}
	var rsp resource.MetadataResponse
	a.Metadata(t.Context(), resource.MetadataRequest{}, &rsp)
	require.Equal(t, "aiven_test", rsp.TypeName)
	require.True(t, rsp.ResourceBehavior.MutableIdentity)
}

func TestResourceIdentitySchema(t *testing.T) {
	noop := func(context.Context, avngen.Client, ResourceData) error { return nil }
	r := NewResource(ResourceOptions{
		IdentityFields:         []string{"project", "id", "region"},
		IdentityFieldsOptional: []string{"region"},
		Create:                 noop,
		Read:                   noop,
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

func TestSplitID(t *testing.T) {
	fields, optional := []string{"foo", "bar", "baz"}, []string{"bar", "baz"}
	for id, want := range map[string][]string{
		"a/b/c": {"a", "b", "c"},
		"a/b":   {"a", "b", ""},
		"a":     {"a", "", ""},
	} {
		got, err := splitID(id, fields, optional)
		require.NoError(t, err)
		require.Equal(t, want, got, id)
	}
	_, err := splitID("a", fields, []string{"baz"})
	require.Error(t, err)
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

			a := &resourceAdapter{
				resource: ResourceOptions{
					SchemaInternal: schema,
					IdentityFields: []string{"id"},
					ModifyPlan: func(_ context.Context, _ avngen.Client, d ResourceData) error {
						d.RequiresReplace(tt.replace...)
						return d.Set("checksum", "new")
					},
				},
			}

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

func TestEqual(t *testing.T) {
	t.Parallel()

	type fooType string
	var fooVar fooType = "foo"
	require.True(t, Equal(fooVar, "foo"))
	require.True(t, Equal(new(fooVar), "foo"))
}

func TestFindOne(t *testing.T) {
	t.Parallel()

	t.Run("returns the matching element", func(t *testing.T) {
		list := []string{"a", "b", "c"}
		got, err := FindOne(list, func(i int) bool { return list[i] == "b" })
		require.NoError(t, err)
		require.Equal(t, "b", got)
	})

	t.Run("predicate uses index, not value", func(t *testing.T) {
		list := []int{10, 20, 30}
		got, err := FindOne(list, func(i int) bool { return i == 2 })
		require.NoError(t, err)
		require.Equal(t, 30, got)
	})

	t.Run("works with struct slices", func(t *testing.T) {
		type item struct {
			id   int
			name string
		}
		list := []item{{1, "alpha"}, {2, "beta"}, {3, "gamma"}}
		got, err := FindOne(list, func(i int) bool { return list[i].id == 2 })
		require.NoError(t, err)
		require.Equal(t, item{2, "beta"}, got)
	})

	t.Run("returns ErrNotFound when no match", func(t *testing.T) {
		list := []string{"a", "b", "c"}
		got, err := FindOne(list, func(i int) bool { return list[i] == "z" })
		require.ErrorIs(t, err, protocore.ErrNotFound)
		require.Empty(t, got)
	})

	t.Run("returns ErrNotFound for empty list", func(t *testing.T) {
		got, err := FindOne([]int{}, func(_ int) bool { return true })
		require.ErrorIs(t, err, protocore.ErrNotFound)
		require.Equal(t, 0, got)
	})

	t.Run("returns ErrNotFound for nil list", func(t *testing.T) {
		got, err := FindOne[int](nil, func(_ int) bool { return true })
		require.ErrorIs(t, err, protocore.ErrNotFound)
		require.Equal(t, 0, got)
	})

	t.Run("returns ErrMultiple wrapped with count when more than one match", func(t *testing.T) {
		list := []string{"a", "b", "a", "c", "a"}
		got, err := FindOne(list, func(i int) bool { return list[i] == "a" })
		require.ErrorIs(t, err, protocore.ErrMultiple)
		require.Contains(t, err.Error(), "3")
		require.Empty(t, got)
	})

	t.Run("returns zero value of struct on error", func(t *testing.T) {
		type item struct{ id int }
		list := []item{{1}, {2}}
		got, err := FindOne(list, func(_ int) bool { return false })
		require.ErrorIs(t, err, protocore.ErrNotFound)
		require.Equal(t, item{}, got)
	})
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

	noop := func(context.Context, avngen.Client, ResourceData) error { return nil }
	for _, tt := range []struct {
		name    string
		options ResourceOptions
		// bare leaves Create and Read unset.
		bare bool
		want string
	}{
		{
			name:    "no Create",
			options: ResourceOptions{Read: noop},
			bare:    true,
			want:    "aiven_test: Create and Read are required",
		},
		{
			name:    "no Read",
			options: ResourceOptions{Create: noop},
			bare:    true,
			want:    "aiven_test: Create and Read are required",
		},
		{
			name:    "delete state without Delete",
			options: ResourceOptions{DeleteState: &DeleteStateOptions{}},
			want:    "aiven_test: DeleteState requires Delete",
		},
		{
			name:    "failed values without desired values",
			options: ResourceOptions{RefreshState: &RefreshStateOptions{Attribute: "state", Failed: []string{"ERROR"}}},
			want:    `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name:    "empty desired values",
			options: ResourceOptions{RefreshState: &RefreshStateOptions{Attribute: "state", Desired: []string{}}},
			want:    `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name:    "refresh attribute without desired values",
			options: ResourceOptions{RefreshState: &RefreshStateOptions{Attribute: "state"}},
			want:    `aiven_test: refresh state condition for "state" has no desired values`,
		},
		{
			name:    "refresh desired values without attribute",
			options: ResourceOptions{RefreshState: &RefreshStateOptions{Desired: []string{"ACTIVE"}}},
			want:    "aiven_test: refresh state condition has no attribute",
		},
		{
			name:    "delete desired values without attribute",
			options: ResourceOptions{Delete: noop, DeleteState: &DeleteStateOptions{Desired: []string{"DELETED"}}},
			want:    "aiven_test: delete state condition has no attribute",
		},
		{
			name:    "conflict options without conflict mode",
			options: ResourceOptions{AlreadyExists: AlreadyExistsAdopt, Conflict: &ConflictOptions{}},
			want:    "aiven_test: Conflict is set if and only if AlreadyExists is AlreadyExistsConflict",
		},
		{
			name:    "conflict mode without conflict options",
			options: ResourceOptions{AlreadyExists: AlreadyExistsConflict},
			want:    "aiven_test: Conflict is set if and only if AlreadyExists is AlreadyExistsConflict",
		},
		{
			name:    "adopt without refresh state",
			options: ResourceOptions{AlreadyExists: AlreadyExistsAdopt},
			want:    "aiven_test: AlreadyExists requires RefreshState",
		},
		{
			name:    "conflict without refresh state",
			options: ResourceOptions{AlreadyExists: AlreadyExistsConflict, Conflict: &ConflictOptions{}},
			want:    "aiven_test: AlreadyExists requires RefreshState",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.options.TypeName = "aiven_test"
			if !tt.bare {
				tt.options.Create, tt.options.Read = noop, noop
			}
			require.PanicsWithValue(t, tt.want, func() { NewResource(tt.options) })
		})
	}
}
