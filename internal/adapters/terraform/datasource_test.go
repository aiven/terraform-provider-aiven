package terraform

import (
	"context"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestDataSourceAdapterOptionalIDFields(t *testing.T) {
	schema := &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
		"id":     {Type: protocore.SchemaTypeString, Computed: true},
		"name":   {Type: protocore.SchemaTypeString},
		"region": {Type: protocore.SchemaTypeString, Computed: true},
		"timeouts": {Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
			"read": {Type: protocore.SchemaTypeString},
		}},
	}}
	raw, err := toTFValue(schema, map[string]any{"name": "connection"})
	require.NoError(t, err)
	config := tfsdk.Config{Raw: raw}
	options := DataSourceOptions{
		Resource: &protocore.Resource{
			TypeName:               "aiven_test",
			Schema:                 schema,
			IdentityFields:         []string{"name", "region"},
			IdentityFieldsOptional: []string{"region"},
			DataSource:             true,
		},
	}
	checkRead := func(t *testing.T, response map[string]any, wantID string) {
		t.Helper()
		opts := options
		opts.Read = func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
			return d.Flatten(response)
		}
		a := NewDataSource(opts)
		var rsp datasource.ReadResponse
		a.Read(t.Context(), datasource.ReadRequest{Config: config}, &rsp)
		require.False(t, rsp.Diagnostics.HasError(), "%v", rsp.Diagnostics)
		state, err := fromTFValue(schema, rsp.State.Raw, false)
		require.NoError(t, err)
		require.Equal(t, wantID, state["id"])
	}

	t.Run("Read omits an absent optional suffix", func(t *testing.T) {
		checkRead(t, map[string]any{"name": "connection"}, "connection")
	})
	t.Run("Read preserves a populated optional suffix", func(t *testing.T) {
		checkRead(t, map[string]any{"name": "connection", "region": "eu-west-1"}, "connection/eu-west-1")
	})
	t.Run("ValidateConfig uses the same ID rules", func(t *testing.T) {
		opts := options
		opts.Read = func(context.Context, avngen.Client, protocore.ResourceData) error { return nil }
		validated := false
		opts.ValidateConfig = func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
			validated = true
			return d.Flatten(map[string]any{"name": "connection"})
		}
		a := NewDataSource(opts).(*datasourceAdapter)
		a.hub = protocore.New(struct{ avngen.Client }{}, nil) // ValidateConfig needs a client
		var rsp datasource.ValidateConfigResponse
		a.ValidateConfig(t.Context(), datasource.ValidateConfigRequest{Config: config}, &rsp)
		require.False(t, rsp.Diagnostics.HasError(), "%v", rsp.Diagnostics)
		require.True(t, validated)
	})
	t.Run("requires Read", func(t *testing.T) {
		require.PanicsWithValue(t, "aiven_test: Read is required", func() {
			NewDataSource(DataSourceOptions{
				Resource: &protocore.Resource{
					TypeName:   "aiven_test",
					Schema:     schema,
					DataSource: true,
				},
			})
		})
	})
}

func TestDataSourceAdapterReadError(t *testing.T) {
	t.Parallel()

	schema := &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
		"id":   {Type: protocore.SchemaTypeString, Computed: true},
		"name": {Type: protocore.SchemaTypeString},
	}}
	raw, err := toTFValue(schema, map[string]any{"name": "connection"})
	require.NoError(t, err)

	opts := DataSourceOptions{
		Resource: &protocore.Resource{
			TypeName:       "aiven_test_read_err",
			Schema:         schema,
			IdentityFields: []string{"name"},
			DataSource:     true,
			Read: func(context.Context, avngen.Client, protocore.ResourceData) error {
				return avngen.Error{Status: http.StatusInternalServerError, Message: "boom"}
			},
		},
	}
	a := NewDataSource(opts).(*datasourceAdapter)

	var rsp datasource.ReadResponse
	a.Read(t.Context(), datasource.ReadRequest{Config: tfsdk.Config{Raw: raw}}, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	require.Equal(t, "failed to read datasource", rsp.Diagnostics.Errors()[0].Summary())
	require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), "boom")
}
