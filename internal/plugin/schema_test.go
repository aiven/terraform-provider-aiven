package plugin_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/protocore/registry"
)

// terraformWording matches Terraform-only text: DescriptionBuilder's sentences and what belongs in
// terraformDescription.
var terraformWording = regexp.MustCompile(
	`(?i)\bterraform\b|toset|forces recreation|as a reference|create_before_destroy|new create plan|PROVIDER_AIVEN_ENABLE_BETA`,
)

// TestSchemaMatchesTerraform checks that the neutral schemas document and protect the fields Terraform does.
func TestSchemaMatchesTerraform(t *testing.T) {
	server, err := providerserver.NewProtocol6WithError(plugin.New("test"))()
	require.NoError(t, err)
	resp, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	require.Empty(t, resp.Diagnostics)

	for _, r := range registry.Resources() {
		schemas, name := resp.ResourceSchemas, r.TypeName
		if r.DataSource {
			schemas, name = resp.DataSourceSchemas, r.TypeName+" data source"
		}
		t.Run(name, func(t *testing.T) {
			s, ok := schemas[r.TypeName]
			require.True(t, ok)
			compareBlock(t, r.TypeName, r.Schema, s.Block)
		})
	}
}

func compareDescription(t *testing.T, path, terraform string, sch *protocore.Schema) {
	assert.Equal(t, terraform != "", sch.Description != "", path)
	// Client-side termination protection exists for Terraform only, and says so.
	if !strings.HasSuffix(path, ".termination_protection") {
		assert.NotRegexp(t, terraformWording, sch.Description, path)
	}
}

func compareBlock(t *testing.T, path string, sch *protocore.Schema, block *tfprotov6.SchemaBlock) {
	compareDescription(t, path, block.Description, sch)
	compareAttributes(t, path, fields(sch), block.Attributes)
	for _, b := range block.BlockTypes {
		if b.TypeName == "timeouts" {
			continue
		}
		prop := fields(sch)[b.TypeName]
		if assert.NotNil(t, prop, path+"."+b.TypeName) {
			compareBlock(t, path+"."+b.TypeName, prop, b.Block)
		}
	}
}

func compareAttributes(t *testing.T, path string, props map[string]*protocore.Schema, attrs []*tfprotov6.SchemaAttribute) {
	for _, a := range attrs {
		p := path + "." + a.Name
		prop := props[a.Name]
		if !assert.NotNil(t, prop, p) {
			continue
		}
		compareDescription(t, p, a.Description, prop)
		assert.Equal(t, a.Sensitive, prop.Sensitive, p)
		if a.NestedType != nil {
			compareAttributes(t, p, fields(prop), a.NestedType.Attributes)
		}
	}
}

// fields returns the properties of an object, or of the object a collection holds.
func fields(sch *protocore.Schema) map[string]*protocore.Schema {
	if sch.Items != nil {
		return sch.Items.Properties
	}
	return sch.Properties
}
