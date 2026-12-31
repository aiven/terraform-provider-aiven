package main

import (
	"encoding/json"
	"strings"
	"testing"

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

func TestGenSchemaUserConfigForceNewPlanModifier(t *testing.T) {
	t.Parallel()

	t.Run("O8: create-only user config option requires replace when configured", func(t *testing.T) {
		t.Parallel()
		userConfig := &Item{
			Name:           "pg_user_config",
			Type:           SchemaTypeObject,
			UserConfigType: "pg",
			Optional:       true,
			Computed:       true,
			Properties: map[string]*Item{
				"admin_password": {
					Name:     "admin_password",
					Type:     SchemaTypeString,
					Optional: true,
					Computed: true,
					ForceNew: true,
				},
				"pg_version": {
					Name:     "pg_version",
					Type:     SchemaTypeString,
					Optional: true,
					Computed: true,
				},
			},
		}
		root := &Item{
			Name:       "root",
			Type:       SchemaTypeObject,
			Properties: map[string]*Item{"pg_user_config": userConfig},
		}
		setParents(root, nil)

		got := genResourceSchemaCode(t, root)
		require.Contains(t, got, `"admin_password": schema.StringAttribute{`)
		require.Contains(t, got, "RequiresReplaceIfConfigured")
		require.NotContains(t, got, "stringplanmodifier.RequiresReplace()")
	})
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

// A configurable object stays a block, and keeps the singleton validator.
func TestGenSchemaAddsSingletonValidatorForOptionalObjectBlocks(t *testing.T) {
	got := genResourceSchemaCode(t, rootWithObject(&Item{
		Name:     "config",
		Type:     SchemaTypeObject,
		Optional: true,
		Computed: true,
		Properties: map[string]*Item{
			"retention_ms": {Name: "retention_ms", Type: SchemaTypeString, Optional: true, Computed: true},
		},
	}))

	require.Contains(t, got, `"config": schema.ListNestedBlock{`)
	require.Contains(t, got, `[]validator.List{listvalidator.SizeAtMost(1)}`)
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

	require.Contains(t, got, `"config": schema.ListNestedBlock{`)
}

func TestGenSchemaAivenNameKeepsLengthLimits(t *testing.T) {
	t.Parallel()

	got := genResourceSchemaCode(t, rootWithObject(&Item{
		Name:      "project",
		Type:      SchemaTypeString,
		Required:  true,
		Format:    StringFormatAivenName,
		MinLength: 2,
		MaxLength: 30,
	}))
	require.Contains(t, got, "validators.AivenName()")
	require.Contains(t, got, "stringvalidator.LengthBetween(2, 30)")
	require.Contains(t, got, "Length must be between `2` and `30`.")
	require.Contains(t, got, "ASCII letters, digits, hyphens and underscores")
}

func TestGenSchemaAddsCIDRValidatorForCIDRFormat(t *testing.T) {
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
	require.Contains(t, got, `"network_cidr": schema.StringAttribute{`)
	require.Contains(t, got, `[]validator.String{validators.CIDR()}`)
	require.NotContains(t, got, "Length")
	require.NotContains(t, got, "length")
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
	require.Contains(t, got, `[]validator.String{validators.IPv4()}`)
	require.Contains(t, got, "Endpoint address. Must be a valid IPv4 address.")
	require.NotContains(t, got, "LengthAtMost")
	value, err := exampleScalarItem(def, root.Properties["user_ip_address"])
	require.NoError(t, err)
	require.Equal(t, "10.20.30.40", value.AsString())
}

// The operations tell that a computed value can't change after Create, whatever its name is.
func TestCreateRootItemKeepsUnchangeableState(t *testing.T) {
	t.Parallel()

	var doc OpenAPIDoc
	require.NoError(t, json.Unmarshal([]byte(`{
		"paths": {
			"/token": {
				"post": {
					"operationId": "TokenCreate",
					"requestBody": {"content":{"application/json":{"schema":{"$ref":"#/components/schemas/CreateIn"}}}},
					"responses": {"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/CreateOut"}}}}}
				},
				"get": {
					"operationId": "TokenGet",
					"responses": {"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Token"}}}}}
				},
				"put": {
					"operationId": "TokenUpdate",
					"requestBody": {"content":{"application/json":{"schema":{"$ref":"#/components/schemas/UpdateIn"}}}},
					"responses": {"200":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/UpdateOut"}}}}}
				}
			}
		},
		"components": {
			"schemas": {
				"CreateIn": {"type":"object","properties":{"description":{"type":"string"}}},
				"CreateOut": {"type":"object","properties":{
					"token_prefix":{"type":"string"},
					"alias":{"type":"string"},
					"full_token":{"type":"string"},
					"opted_out":{"type":"string"},
					"status":{"type":"string","enum":["current","deleted"]},
					"revision":{"type":"string"},
					"last_ip":{"type":"string"},
					"description":{"type":"string"}
				}},
				"Token": {"type":"object","properties":{
					"token_prefix":{"type":"string"},
					"alias":{"type":"string"},
					"last_ip":{"type":"string"},
					"currently_active":{"type":"boolean"}
				}},
				"UpdateIn": {"type":"object","properties":{"alias":{"type":"string"},"description":{"type":"string"}}},
				"UpdateOut": {"type":"object","properties":{"revision":{"type":"string"}}}
			}
		}
	}`), &doc))
	def := &Definition{
		Resource:       &SchemaMeta{},
		IdentityFields: []string{"token_prefix", "alias"},
		Operations: Operations{
			{ID: "TokenCreate", Type: OperationCreate},
			{ID: "TokenGet", Type: OperationRead},
			{ID: "TokenUpdate", Type: OperationUpdate},
		},
		Schema: map[string]*Item{
			"alias":     {OverrideOptional: new(false), OverrideComputed: new(true)},
			"opted_out": {OverrideUseStateForUnknown: new(false)},
		},
	}
	root, err := createRootItem(&Scope{OpenAPI: &doc, Definition: def, CurrentMeta: def.Resource})
	require.NoError(t, err)

	for name, want := range map[string]bool{
		"token_prefix":     true,  // an identity field
		"alias":            false, // an identity field that Update sends
		"full_token":       true,  // only Create returns it
		"opted_out":        false, // the definition wins
		"status":           false, // only Create returns it, but an enum may change
		"revision":         false, // Update returns it too
		"last_ip":          false, // Read returns it too
		"currently_active": false, // only Read returns it
		"description":      false, // the user sets it
	} {
		require.Contains(t, root.Properties, name)
		require.Equal(t, want, root.Properties[name].UsesStateForUnknown(), name)
	}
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
		{item: &Item{Name: "project", Type: SchemaTypeString}, want: ""},
		{item: &Item{Name: "service_name", Type: SchemaTypeString}, want: ""},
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
	require.Equal(t, 2, strings.Count(got, "validators.CIDR()"))
	require.Contains(t, got, "\"Network range. For example, `192.168.0.0/24`.\"")
}

func TestGenSchemaAddsUUIDValidatorForUUIDFormat(t *testing.T) {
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
	require.Contains(t, got, `[]validator.String{validators.UUID()}`)
	require.NotContains(t, got, "Length")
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
