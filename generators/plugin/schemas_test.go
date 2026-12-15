package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/dave/jennifer/jen"
	"github.com/stretchr/testify/require"
)

// rootWithObject builds a resource root that holds a single object property.
func rootWithObject(object *Item) *Item {
	root := &Item{
		Name:       "root",
		Type:       SchemaTypeObject,
		Properties: map[string]*Item{object.Name: object},
	}

	object.Parent = root
	for _, v := range object.Properties {
		v.Parent = object
	}
	return root
}

func genResourceSchemaCode(t *testing.T, root *Item) string {
	t.Helper()

	code, err := genSchema(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	return renderCode(t, code)
}

// genResourceSchemaInternalCode renders the protocore schema with its whitespace collapsed.
func genResourceSchemaInternalCode(t *testing.T, root *Item) string {
	t.Helper()

	code, err := genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	return strings.Join(strings.Fields(renderCode(t, code)), " ")
}

// A read-only collection renders as a computed attribute, see Item.RendersAsAttribute.
func TestGenSchemaRendersReadOnlyObjectAsAttribute(t *testing.T) {
	got := genResourceSchemaCode(t, rootWithObject(&Item{
		Name:     "current_deployment",
		Type:     SchemaTypeObject,
		Computed: true,
		Properties: map[string]*Item{
			"status": {Name: "status", Type: SchemaTypeString, Computed: true},
		},
	}))

	require.Contains(t, got, `"current_deployment": schema.ListNestedAttribute{`)
	// Validators only see the configuration.
	require.NotContains(t, got, "listvalidator")
}

// The collection keeps its state value, otherwise it plans as unknown on an update.
func TestGenSchemaKeepsReadOnlyCollectionState(t *testing.T) {
	for name, keep := range map[string]bool{"default": false, "useStateForUnknown": true} {
		t.Run(name, func(t *testing.T) {
			object := &Item{
				Name:     "components",
				Type:     SchemaTypeObject,
				Computed: true,
				Properties: map[string]*Item{
					"host": {Name: "host", Type: SchemaTypeString, Computed: true},
				},
			}
			if keep {
				object.OverrideUseStateForUnknown = new(true)
			}

			got := genResourceSchemaCode(t, rootWithObject(object))
			require.Contains(t, got, `"components": schema.ListNestedAttribute{`)
			// The only list in the schema
			modifier := `[]planmodifier.List{listplanmodifier.UseStateForUnknown()}`
			require.Equal(t, keep, strings.Contains(got, modifier), got)
		})
	}
}

func TestGenSchemaRendersEmptyCollectionDefault(t *testing.T) {
	ips := func(value any) *Item {
		item := &Item{
			Name:     "static_ips",
			Type:     SchemaTypeArray,
			Optional: true,
			Computed: true,
			Default:  value,
		}
		item.Items = &Item{Name: "static_ips", Type: SchemaTypeString, Parent: item}
		return item
	}

	got := genResourceSchemaCode(t, rootWithObject(ips([]any{})))
	require.Contains(t, got, "setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{}))")

	_, err := genSchema(&Definition{Resource: &SchemaMeta{}}, resourceType, rootWithObject(ips([]any{"ip"})))
	require.ErrorContains(t, err, "only an empty default")
}

// Objects and ordered lists take different paths through the internal schema generator.
func TestGenSchemaInternalMarksReadOnlyCollectionsAsAttributes(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"current_deployment": {
				Name:     "current_deployment",
				Type:     SchemaTypeObject,
				Computed: true,
				Properties: map[string]*Item{
					"status": {Name: "status", Type: SchemaTypeString, Computed: true},
				},
			},
			"application_versions": {
				Name:     "application_versions",
				Type:     SchemaTypeArrayOrdered,
				Computed: true,
				Items: &Item{
					Name:     "application_versions",
					Type:     SchemaTypeObject,
					Computed: true,
					Properties: map[string]*Item{
						"version": {Name: "version", Type: SchemaTypeInteger, Computed: true},
					},
				},
			},
		},
	}
	setParents(root, nil)

	code, err := genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	got := strings.Join(strings.Fields(renderCode(t, code)), " ")
	require.Contains(t, got, `"current_deployment": &protocore.Schema{ Computed: true, IsAttribute: true,`)
	require.Contains(t, got, `"application_versions": &protocore.Schema{ Computed: true, IsAttribute: true,`)
}

// Only the resource's user config block is marked, not its nested blocks or the data source's block.
func TestGenSchemaInternalMarksUserConfig(t *testing.T) {
	userConfig := &Item{
		Name:           "datadog_user_config",
		Type:           SchemaTypeObject,
		UserConfigType: "datadog",
		Computed:       true,
		Properties: map[string]*Item{
			"opensearch": {
				Name:       "opensearch",
				Type:       SchemaTypeObject,
				Computed:   true,
				Properties: map[string]*Item{"enabled": {Name: "enabled", Type: SchemaTypeBoolean, Computed: true}},
			},
		},
	}
	root := &Item{Name: "root", Type: SchemaTypeObject, Properties: map[string]*Item{"datadog_user_config": userConfig}}
	setParents(root, nil)

	for _, entity := range []entityType{resourceType, datasourceType} {
		code, err := genSchemaInternal(&Definition{Resource: &SchemaMeta{}, Datasource: &SchemaMeta{}}, entity, root)
		require.NoError(t, err)
		got := renderCode(t, code)
		if entity == resourceType {
			require.Equal(t, 1, strings.Count(got, "IsUserConfig: true"))
		} else {
			require.NotContains(t, got, "IsUserConfig")
		}
	}
}

// Only the optional fields of a user config list item get their API default, an integer as an int.
func TestGenSchemaInternalSetsUserConfigItemDefaults(t *testing.T) {
	scalar := func(name string, typ SchemaType, value any) *Item {
		return &Item{Name: name, Type: typ, Optional: true, Computed: true, DocDefault: value}
	}
	userConfig := &Item{
		Name:           "foo_user_config",
		Type:           SchemaTypeObject,
		UserConfigType: "foo",
		Optional:       true,
		Computed:       true,
		Properties: map[string]*Item{
			"option": scalar("option", SchemaTypeString, "top"),
			"tables": {
				Name:     "tables",
				Type:     SchemaTypeArrayOrdered,
				Optional: true,
				Computed: true,
				Items: &Item{
					Name:     "tables",
					Type:     SchemaTypeObject,
					Optional: true,
					Computed: true,
					Properties: map[string]*Item{
						"mode":  scalar("mode", SchemaTypeString, "earliest"),
						"size":  scalar("size", SchemaTypeInteger, float64(1000000)),
						"ratio": scalar("ratio", SchemaTypeNumber, 0.5),
						"group": {Name: "group", Type: SchemaTypeString, Required: true, DocDefault: "clickhouse"},
					},
				},
			},
		},
	}
	root := &Item{Name: "root", Type: SchemaTypeObject, Properties: map[string]*Item{"foo_user_config": userConfig}}
	setParents(root, nil)

	def := &Definition{Resource: &SchemaMeta{}, Datasource: &SchemaMeta{}}
	code, err := genSchemaInternal(def, resourceType, root)
	require.NoError(t, err)
	got := strings.Join(strings.Fields(renderCode(t, code)), " ")
	require.Contains(t, got, `Default: "earliest"`)
	require.Contains(t, got, `Default: 1000000,`)
	require.Contains(t, got, `Default: 0.5`)
	require.NotContains(t, got, `"top"`)
	require.NotContains(t, got, `"clickhouse"`)

	code, err = genSchemaInternal(def, datasourceType, root)
	require.NoError(t, err)
	require.NotContains(t, renderCode(t, code), "Default")
}

// The rules go on the configured fields, an array's item enum on its items.
func TestGenSchemaInternalEmitsRules(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"name": {
				Name:          "name",
				Type:          SchemaTypeString,
				Required:      true,
				ForceNew:      true,
				MinLength:     1,
				MaxLength:     63,
				Pattern:       "^[a-z]+$",
				ConflictsWith: []string{"alias", "label"},
				ExactlyOneOf:  []string{"label"},
			},
			"alias": {Name: "alias", Type: SchemaTypeString, Optional: true},
			"label": {Name: "label", Type: SchemaTypeString, Optional: true},
			"cidr":  {Name: "cidr", Type: SchemaTypeString, Optional: true, Format: StringFormatCIDR, MaxLength: 43},
			"tags": {
				Name:     "tags",
				Type:     SchemaTypeArray,
				Optional: true,
				MaxItems: 5,
				Items:    &Item{Name: "tags", Type: SchemaTypeString, Enum: []any{"b", "a", "b"}},
			},
			"host": {Name: "host", Type: SchemaTypeString, Computed: true, MaxLength: 255},
			"block": {
				Name:     "block",
				Type:     SchemaTypeObject,
				Optional: true,
				Properties: map[string]*Item{
					"size":  {Name: "size", Type: SchemaTypeInteger, Optional: true, ForceNew: true, Minimum: "1", Maximum: "9"},
					"count": {Name: "count", Type: SchemaTypeInteger, Optional: true, Minimum: "0"},
					"ratio": {Name: "ratio", Type: SchemaTypeNumber, Optional: true, Maximum: "99.5"},
				},
			},
		},
	}
	setParents(root, nil)

	code, err := genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	got := renderCode(t, code)
	name := schemaField(t, got, "name")
	for _, want := range []string{
		"ForceNew: true",
		"MinLength: 1",
		"MaxLength: 63",
		`Pattern: "^[a-z]+$"`,
		`ConflictsWith: []string{"alias"}`,
		`ExactlyOneOf: []string{"label"}`,
	} {
		require.Contains(t, name, want)
	}

	cidr := schemaField(t, got, "cidr")
	require.Contains(t, cidr, "Format: protocore.FormatCIDR")
	require.NotContains(t, cidr, "MaxLength", "a format supersedes the length")

	tags := schemaField(t, got, "tags")
	require.Contains(t, tags, "MaxItems: 5")
	require.Contains(t, schemaField(t, tags, "Items"), `Enum: []any{"a", "b"}`)

	require.NotContains(t, schemaField(t, got, "host"), "MaxLength", "a computed field isn't configured")

	size := schemaField(t, got, "size")
	require.Contains(t, size, "ForceNew: true")
	require.Contains(t, size, `Minimum: "1"`)
	require.Contains(t, size, `Maximum: "9"`)
	require.Contains(t, schemaField(t, got, "count"), `Minimum: "0"`)
	require.Contains(t, schemaField(t, got, "ratio"), `Maximum: "99.5"`)
}

// Other tools hide the composed id, a write-only field with the fields required with it, and a
// deprecated field the API doesn't have.
func TestGenSchemaInternalMarksTerraformOnly(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"id":         {Name: "id", Type: SchemaTypeString, Computed: true, Virtual: true},
			"secret_wo":  {Name: "secret_wo", Type: SchemaTypeString, Optional: true, WriteOnly: true, AlsoRequires: []string{"secret_ver"}},
			"secret_ver": {Name: "secret_ver", Type: SchemaTypeInteger, Optional: true},
			"old":        {Name: "old", Type: SchemaTypeString, Optional: true, DeprecationMessage: "Use name."},
			"name":       {Name: "name", Type: SchemaTypeString, Optional: true},
		},
	}
	setParents(root, nil)

	code, err := genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	got := renderCode(t, code)
	for _, name := range []string{"id", "secret_wo", "secret_ver", "old"} {
		require.Contains(t, schemaField(t, got, name), "TerraformOnly: true", name)
	}
	require.NotContains(t, schemaField(t, got, "name"), "TerraformOnly")
	require.False(t, terraformOnly(&Item{DeprecationMessage: "Use name.", AppearsIn: CreateHandler | RequestBody}))

	root.Properties["old"].ExactlyOneOf = []string{"old", "name"}
	code, err = genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)
	require.Contains(t, schemaField(t, renderCode(t, code), "name"), `ExactlyOneOf: []string{"old", "name"}`, "carries the group of a hidden field")

	root.Properties["name"].AlsoRequires = []string{"old"}
	_, err = genSchemaInternal(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.ErrorContains(t, err, `name: requires "old", which only Terraform has`)
}

// A data source lookup is Terraform's only: its groups are validators, not protocore rules.
func TestDatasourceGroupsAreTerraformValidators(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"group_id": {Name: "group_id", Type: SchemaTypeString, Optional: true, FromSchemaOverride: true, MaxLength: 36, ConflictsWith: []string{"name"}},
			"name":     {Name: "name", Type: SchemaTypeString, Optional: true},
		},
	}
	setParents(root, nil)

	def := &Definition{Datasource: &SchemaMeta{}}
	code, err := genSchemaInternal(def, datasourceType, root)
	require.NoError(t, err)
	groupID := schemaField(t, renderCode(t, code), "group_id")
	require.Contains(t, groupID, "MaxLength: 36")
	require.NotContains(t, groupID, "ConflictsWith")

	values, err := genAttributeValues(def, datasourceType, root.Properties["group_id"])
	require.NoError(t, err)
	require.Contains(t, renderCode(t, jen.Var().Id("v").Op("=").Add(values["Validators"])), "stringvalidator.ConflictsWith(")
}

// schemaField returns the rendered &protocore.Schema{...} of the field name in code, or the Items of the field.
func schemaField(t *testing.T, code, name string) string {
	t.Helper()
	prefix := fmt.Sprintf("%q: &protocore.Schema{", name)
	if name == "Items" {
		prefix = "Items: &protocore.Schema{"
	}
	start := strings.Index(code, prefix)
	require.NotEqual(t, -1, start, "no field %s in:\n%s", name, code)
	depth := 0
	for i := start + len(prefix) - 1; i < len(code); i++ {
		switch code[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return strings.Join(strings.Fields(code[start:i+1]), " ")
			}
		}
	}
	t.Fatalf("unbalanced braces in:\n%s", code)
	return ""
}

// The outermost user config lists of objects get the items modifier, a list in a list item doesn't: the outer one plans it.
func TestGenSchemaAddsUserConfigItemsPlanModifier(t *testing.T) {
	objects := func(name string, props map[string]*Item) *Item {
		return &Item{
			Name:     name,
			Type:     SchemaTypeArrayOrdered,
			Optional: true,
			Computed: true,
			Items:    &Item{Name: name, Type: SchemaTypeObject, Optional: true, Computed: true, Properties: props},
		}
	}
	field := func(name string) map[string]*Item {
		return map[string]*Item{name: {Name: name, Type: SchemaTypeString, Optional: true, Computed: true}}
	}
	userConfig := &Item{
		Name:           "foo_user_config",
		Type:           SchemaTypeObject,
		UserConfigType: "foo",
		Optional:       true,
		Computed:       true,
		Properties: map[string]*Item{
			"top": objects("top", field("a")),
			"object": {
				Name:       "object",
				Type:       SchemaTypeObject,
				Optional:   true,
				Computed:   true,
				Properties: map[string]*Item{"in_object": objects("in_object", field("b"))},
			},
			"outer": objects("outer", map[string]*Item{"in_item": objects("in_item", field("c"))}),
		},
	}
	root := &Item{Name: "root", Type: SchemaTypeObject, Properties: map[string]*Item{"foo_user_config": userConfig}}
	setParents(root, nil)

	def := &Definition{typeName: "aiven_foo", Resource: &SchemaMeta{}, Datasource: &SchemaMeta{}}
	code, err := genSchema(def, resourceType, root)
	require.NoError(t, err)
	got := strings.Join(strings.Fields(renderCode(t, code)), " ")
	require.Equal(t, 3, strings.Count(got, "terraform.UserConfigItemsPlanModifier(func() *protocore.Schema { return foo.Resource.Schema })"), got)

	code, err = genSchema(def, datasourceType, root)
	require.NoError(t, err)
	require.NotContains(t, renderCode(t, code), "UserConfigItemsPlanModifier")
}

// A configurable object stays a block of at most one item.
func TestGenSchemaAddsSingletonRuleForOptionalObjectBlocks(t *testing.T) {
	root := rootWithObject(&Item{
		Name:     "config",
		Type:     SchemaTypeObject,
		Optional: true,
		Computed: true,
		Properties: map[string]*Item{
			"retention_ms": {Name: "retention_ms", Type: SchemaTypeString, Optional: true, Computed: true},
		},
	})

	require.Contains(t, genResourceSchemaCode(t, root), `"config": schema.ListNestedBlock{`)
	require.Contains(t, schemaField(t, genResourceSchemaInternalCode(t, root), "config"), "MaxItems: 1")
}

// One settable field is enough to keep the block syntax.
func TestGenSchemaKeepsObjectWithOptionalFieldAsBlock(t *testing.T) {
	got := genResourceSchemaCode(t, rootWithObject(&Item{
		Name:     "config",
		Type:     SchemaTypeObject,
		Computed: true,
		Properties: map[string]*Item{
			"retention_ms": {Name: "retention_ms", Type: SchemaTypeString, Optional: true},
		},
	}))

	require.Contains(t, strings.Join(strings.Fields(got), " "), `"config": schema.ListNestedBlock{`)
}

func TestGenSchemaAddsCIDRRuleForCIDRFormat(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"network_cidr": {
				Name:      "network_cidr",
				Type:      SchemaTypeString,
				Required:  true,
				Format:    StringFormatCIDR,
				MaxLength: 18,
			},
		},
	}
	root.Properties["network_cidr"].Parent = root

	code, err := genSchema(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)

	got := renderCode(t, code)
	require.NotContains(t, got, "Length")
	require.NotContains(t, got, "length")
	field := schemaField(t, genResourceSchemaInternalCode(t, root), "network_cidr")
	require.Contains(t, field, "Format: protocore.FormatCIDR")
	require.NotContains(t, field, "MaxLength")
}

func TestGenSchemaIPv4FromOpenAPI(t *testing.T) {
	// Only the request declares the format. The read response must not erase it,
	// and no field override in the resource definition should be necessary.
	var doc OpenAPIDoc
	require.NoError(t, json.Unmarshal([]byte(`{
		"paths": {
			"/project/{project}/connection": {
				"post": {
					"operationId": "ConnectionCreate",
					"parameters": [{"$ref":"#/components/parameters/project"}],
					"requestBody": {"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Request"}}}}
				},
				"get": {
					"operationId": "ConnectionGet",
					"parameters": [{"$ref":"#/components/parameters/project"}],
					"responses": {"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Response"}}}}}
				}
			}
		},
		"components": {
			"parameters": {"project":{"in":"path","name":"project","required":true,"schema":{"type":"string"}}},
			"schemas": {
				"Request": {
					"type":"object", "required":["user_ip_address"],
					"properties":{"user_ip_address":{"type":"string","format":"ipv4","maxLength":15,"description":"Endpoint address."}}
				},
				"Response": {
					"type":"object",
					"properties":{"user_ip_address":{"type":"string","description":"Endpoint address."}}
				}
			}
		}
	}`), &doc))
	def := &Definition{
		Resource:       &SchemaMeta{},
		IdentityFields: []string{"project"},
		Operations: Operations{
			{ID: "ConnectionCreate", Type: OperationCreate},
			{ID: "ConnectionGet", Type: OperationRead},
		},
	}
	root, err := createRootItem(&Scope{OpenAPI: &doc, Definition: def, CurrentMeta: def.Resource})
	require.NoError(t, err)
	require.Equal(t, StringFormatIPv4, root.Properties["user_ip_address"].Format)
	got := genResourceSchemaCode(t, root)
	require.Contains(t, got, "Endpoint address. Must be a valid IPv4 address.")
	require.NotContains(t, got, "LengthAtMost")
	field := schemaField(t, genResourceSchemaInternalCode(t, root), "user_ip_address")
	require.Contains(t, field, "Format: protocore.FormatIPv4")
	require.NotContains(t, field, "MaxLength")
	value, err := exampleScalarItem(def, root.Properties["user_ip_address"])
	require.NoError(t, err)
	require.Equal(t, "10.20.30.40", value.AsString())
}

func TestItemFormat(t *testing.T) {
	t.Parallel()

	list := &Item{Name: "peer_cidrs", Type: SchemaTypeArray}
	list.Items = &Item{Name: "peer_cidrs", Type: SchemaTypeString, Parent: list}

	cases := []struct {
		item *Item
		want StringFormat
	}{
		{item: &Item{Name: "reserved_cidr", Type: SchemaTypeString}, want: StringFormatCIDR},
		{item: &Item{Name: "reserved_cidr", Type: SchemaTypeString, MaxLength: 18}, want: StringFormatIPv4CIDR},
		{item: &Item{Name: "reserved_cidr", Type: SchemaTypeString, MaxLength: 43}, want: StringFormatCIDR},
		{item: &Item{Name: "network_cidr", Type: SchemaTypeString, Format: StringFormatUUID}, want: StringFormatUUID},
		{item: &Item{Name: "address", Type: SchemaTypeString, Format: StringFormatIPv4}, want: StringFormatIPv4},
		{item: &Item{Name: "user_ip_address", Type: SchemaTypeString, MaxLength: 15}, want: ""},
		{item: &Item{Name: "network", Type: SchemaTypeString}, want: ""},
		{item: &Item{Name: "uuid", Type: SchemaTypeString}, want: StringFormatUUID},
		{item: &Item{Name: "peering_connection_id", Type: SchemaTypeString, MinLength: 36, MaxLength: 36}, want: ""},
		{item: &Item{Name: "uuid", Type: SchemaTypeInteger}, want: ""},
		{item: list, want: ""},
		{item: list.Items, want: StringFormatCIDR},
	}
	for _, c := range cases {
		require.Equal(t, c.want, itemFormat(c.item), c.item.Name)
	}
}

func TestGenSchemaAddsCIDRHintWithoutIPExample(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"reserved_cidr": {
				Name:        "reserved_cidr",
				Type:        SchemaTypeString,
				Description: "Reserved range.",
				Required:    true,
			},
			"network_cidr": {
				Name:        "network_cidr",
				Type:        SchemaTypeString,
				Description: "Network range. For example, `192.168.0.0/24`.",
				Required:    true,
				Format:      StringFormatCIDR,
			},
		},
	}
	for _, p := range root.Properties {
		p.Parent = root
	}

	code, err := genSchema(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)

	got := renderCode(t, code)
	require.Contains(t, got, "\"Reserved range. Must be a valid CIDR block, for example `10.0.0.0/24`.\"")
	require.Equal(t, 2, strings.Count(genResourceSchemaInternalCode(t, root), "Format: protocore.FormatCIDR"))
	require.Contains(t, got, "\"Network range. For example, `192.168.0.0/24`.\"")
}

func TestGenSchemaAddsUUIDRuleForUUIDFormat(t *testing.T) {
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"tenant_id": {
				Name:        "tenant_id",
				Type:        SchemaTypeString,
				Description: "Tenant ID.",
				Required:    true,
				Format:      StringFormatUUID,
				MinLength:   36,
				MaxLength:   1024,
			},
			"app_id": {
				Name:        "app_id",
				Type:        SchemaTypeString,
				Description: "App ID in UUID4 form.",
				Required:    true,
				Format:      StringFormatUUID,
			},
		},
	}
	for _, p := range root.Properties {
		p.Parent = root
	}

	code, err := genSchema(&Definition{Resource: &SchemaMeta{}}, resourceType, root)
	require.NoError(t, err)

	got := renderCode(t, code)
	require.Contains(t, got, `"tenant_id": schema.StringAttribute{`)
	require.NotContains(t, got, "Length")
	internal := genResourceSchemaInternalCode(t, root)
	require.Equal(t, 2, strings.Count(internal, "Format: protocore.FormatUUID"))
	require.NotContains(t, internal, "Length")
	require.NotContains(t, got, "length")
	require.Contains(t, got, `"Tenant ID. Must be a valid UUID."`)
	require.Contains(t, got, `"App ID in UUID4 form."`)
}

func TestTerraformDescriptionJoins(t *testing.T) {
	def := &Definition{
		typeName:   "aiven_test",
		Resource:   &SchemaMeta{},
		Datasource: &SchemaMeta{},
	}
	field := &Item{
		Name:                 "field",
		Type:                 SchemaTypeString,
		Optional:             true,
		Description:          "Field neutral.",
		TerraformDescription: "Field terraform.",
	}
	root := &Item{
		Name:                 "root",
		Type:                 SchemaTypeObject,
		Description:          "Neutral root.",
		TerraformDescription: "Terraform root.",
		Properties:           map[string]*Item{"field": field},
	}
	setParents(root, nil)

	resTF, err := genSchema(def, resourceType, root)
	require.NoError(t, err)
	resCode := renderCode(t, resTF)
	require.Contains(t, resCode, `Neutral root.\n\nTerraform root.`)
	require.Contains(t, resCode, "Field neutral. Field terraform.")

	resInternal, err := genSchemaInternal(def, resourceType, root)
	require.NoError(t, err)
	resInternalCode := renderCode(t, resInternal)
	require.Contains(t, resInternalCode, `Description: "Neutral root.`)
	require.NotContains(t, resInternalCode, "Terraform root")

	dsTF, err := genSchema(def, datasourceType, root)
	require.NoError(t, err)
	dsCode := renderCode(t, dsTF)
	require.Contains(t, dsCode, `Neutral root.\n\nTerraform root.`)
	require.Contains(t, dsCode, "Field neutral.")
	require.NotContains(t, dsCode, "Field terraform")
}

func TestDatasourcePasswordDescriptionOmitsPasswordWo(t *testing.T) {
	def := &Definition{typeName: "aiven_test", Resource: &SchemaMeta{}, Datasource: &SchemaMeta{}}
	root := &Item{
		Name: "root",
		Type: SchemaTypeObject,
		Properties: map[string]*Item{
			"password": {
				Name:          "password",
				Type:          SchemaTypeString,
				Optional:      true,
				Sensitive:     true,
				Description:   "The password of the service user.",
				ConflictsWith: []string{"password_wo"},
			},
		},
	}
	setParents(root, nil)

	code, err := genSchema(def, datasourceType, root)
	require.NoError(t, err)
	require.NotContains(t, renderCode(t, code), "password_wo")
}
