package terraform

import (
	"context"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func validateTestSchema() *protocore.Schema {
	return &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":   {Type: protocore.SchemaTypeString, Computed: true},
			"name": {Type: protocore.SchemaTypeString, MinLength: 3},
			"zone": {Type: protocore.SchemaTypeString, ExactlyOneOf: []string{"region"}},
			"region": {
				Type:         protocore.SchemaTypeString,
				ExactlyOneOf: []string{"zone"},
			},
			"block": {
				Type:     protocore.SchemaTypeList,
				IsObject: true,
				MaxItems: 1,
				Items: &protocore.Schema{
					Type:       protocore.SchemaTypeObject,
					Properties: map[string]*protocore.Schema{"size": {Type: protocore.SchemaTypeInt, Minimum: "1"}},
				},
			},
			"tags": {
				Type:  protocore.SchemaTypeSet,
				Items: &protocore.Schema{Type: protocore.SchemaTypeString, Enum: []any{"a", "b"}},
			},
			"labels": {
				Type:  protocore.SchemaTypeMap,
				Items: &protocore.Schema{Type: protocore.SchemaTypeString, MaxLength: 2},
			},
			"timeouts": {
				Type:       protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{"read": {Type: protocore.SchemaTypeString}},
			},
		},
	}
}

// The adapter reports each broken schema rule on its attribute, before Configure too.
func TestResourceAdapterValidateConfigRules(t *testing.T) {
	schema := validateTestSchema()
	validate := func(t *testing.T, config map[string]any) diag.Diagnostics {
		t.Helper()
		raw, err := toTFValue(schema, config)
		require.NoError(t, err)
		a := NewResource(ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test",
				Schema:         schema,
				IdentityFields: []string{"id"},
				Create:         func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
				Read:           func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
				ValidateConfig: func(context.Context, avngen.Client, protocore.ResourceData) error {
					t.Error("ValidateConfig needs a client")
					return nil
				},
			},
		}).(resource.ResourceWithValidateConfig)
		var rsp resource.ValidateConfigResponse
		a.ValidateConfig(t.Context(), resource.ValidateConfigRequest{Config: tfsdk.Config{Raw: raw}}, &rsp)
		return rsp.Diagnostics
	}

	t.Run("broken rules", func(t *testing.T) {
		diags := validate(t, map[string]any{
			"name":   "ab",
			"block":  []any{map[string]any{"size": 0}},
			"tags":   []any{"c"},
			"labels": map[string]any{"k": "long"},
		})
		got := make(map[string]string)
		for _, d := range diags {
			require.Equal(t, diag.SeverityError, d.Severity())
			got[d.(diag.DiagnosticWithPath).Path().String()] = d.Detail()
		}
		require.Equal(t, map[string]string{
			"name":          "name: length must be at least 3",
			"block[0].size": "block[0].size: must be at least 1",
			"tags":          `tags: must be one of "a", "b"`,
			`labels["k"]`:   `labels["k"]: length must be at most 2`,
			"region":        "region: exactly one of region, zone must be set, got 0",
		}, got)
	})

	t.Run("unknown values pass", func(t *testing.T) {
		diags := validate(t, map[string]any{"name": protocore.Unknown, "zone": protocore.Unknown})
		require.False(t, diags.HasError(), "%v", diags)
	})
}

func TestAttributePath(t *testing.T) {
	schema := validateTestSchema()
	for key, want := range map[string]path.Path{
		"name":          path.Root("name"),
		"block.0.size":  path.Root("block").AtListIndex(0).AtName("size"),
		"tags.0":        path.Root("tags"),
		"labels.k":      path.Root("labels").AtMapKey("k"),
		"unknown.field": path.Root("unknown"),
	} {
		require.Equal(t, want, attributePath(schema, key), key)
	}
}
