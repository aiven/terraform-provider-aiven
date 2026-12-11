package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/dave/jennifer/jen"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestGenGenericView_IncludeSecrets(t *testing.T) {
	t.Parallel()

	projectProp := &Item{
		Name:                "project",
		Type:                SchemaTypeString,
		Required:            true,
		IDAttribute:         true,
		IDAttributePosition: 0,
		AppearsIn:           Operations{{ID: "ServiceUserGet", Type: OperationRead}}.AppearsInID("ServiceUserGet", OperationRead, PathParameter),
	}
	serviceProp := &Item{
		Name:                "service_name",
		Type:                SchemaTypeString,
		Required:            true,
		IDAttribute:         true,
		IDAttributePosition: 1,
		AppearsIn:           projectProp.AppearsIn,
	}
	userProp := &Item{
		Name:                "username",
		Type:                SchemaTypeString,
		Required:            true,
		IDAttribute:         true,
		IDAttributePosition: 2,
		AppearsIn:           projectProp.AppearsIn,
	}
	passwordProp := &Item{
		Name:      "password",
		Type:      SchemaTypeString,
		Computed:  true,
		Sensitive: true,
		AppearsIn: Operations{{ID: "ServiceUserGet", Type: OperationRead}}.AppearsInID("ServiceUserGet", OperationRead, ResponseBody),
	}

	item := &Item{Properties: map[string]*Item{
		"project":      projectProp,
		"service_name": serviceProp,
		"username":     userProp,
		"password":     passwordProp,
	}}
	setParents(item, nil)

	def := &Definition{
		Resource:      &SchemaMeta{},
		ClientHandler: "service",
		Operations: []*Operation{{
			ID:             "ServiceUserGet",
			Type:           OperationRead,
			ResultKey:      "user",
			IncludeSecrets: true,
			Response:       &OASchema{Properties: map[string]*OASchema{"password": {}}},
		}},
	}

	code, err := genGenericView(def, item, OperationRead)
	require.NoError(t, err)
	got := renderCode(t, code)
	require.Contains(t, got, "client.ServiceUserGet(ctx, d.Get(\"project\").(string), d.Get(\"service_name\").(string), d.Get(\"username\").(string), protocore.IncludeSecrets(ctx))")
}

func TestGenNewResourceIdentityFields(t *testing.T) {
	newDef := func(t *testing.T, config string) *Definition {
		t.Helper()
		var def Definition
		decoder := yaml.NewDecoder(strings.NewReader(config))
		decoder.KnownFields(true)
		require.NoError(t, decoder.Decode(&def))
		def.Resource, def.Datasource = &SchemaMeta{}, &SchemaMeta{}
		return &def
	}
	item := &Item{Properties: map[string]*Item{
		"id":        {Type: SchemaTypeString, Computed: true},
		"project":   {Name: "project", Type: SchemaTypeString, Required: true, IDAttribute: true},
		"remote_id": {Name: "remote_id", Type: SchemaTypeString, Computed: true, IDAttribute: true, IDAttributePosition: 1},
		"region":    {Type: SchemaTypeString},
		"count":     {Type: SchemaTypeInteger},
		"token":     {Type: SchemaTypeString, WriteOnly: true},
	}}
	optionalItem := &Item{Properties: map[string]*Item{
		"project":   item.Properties["project"],
		"remote_id": item.Properties["remote_id"],
		"region":    {Name: "region", Type: SchemaTypeString, IDAttribute: true, IDAttributePosition: 2},
	}}

	t.Run("generates identity fields from ID attributes", func(t *testing.T) {
		def := newDef(t, "{identityFields: [project, remote_id]}")
		code, err := genResourceCode(resourceType, def, item, false)
		require.NoError(t, err)
		require.Contains(t, renderCode(t, code), `IdentityFields: []string{"project", "remote_id"}`)
	})

	userItem := &Item{Properties: map[string]*Item{
		"id":      item.Properties["id"],
		"project": item.Properties["project"],
		"name":    {Name: "name", Type: SchemaTypeString, Required: true, IDAttribute: true, IDAttributePosition: 1},
	}}
	for _, root := range []*Item{item, userItem} {
		for _, prop := range root.Properties {
			prop.Parent = root
		}
	}
	t.Run("defaults to conflict for an identity the user sets", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef(t, "{identityFields: [project, name]}"), userItem, false)
		require.NoError(t, err)
		got := strings.Join(strings.Fields(renderCode(t, code)), " ")
		require.Contains(t, got, `AlreadyExists: protocore.AlreadyExistsConflict`)
	})

	t.Run("upsert claims nothing", func(t *testing.T) {
		def := newDef(t, "{identityFields: [project, name]}")
		def.Resource = &SchemaMeta{AlreadyExists: AlreadyExistsUpsert}
		code, err := genResourceCode(resourceType, def, userItem, false)
		require.NoError(t, err)
		got := strings.Join(strings.Fields(renderCode(t, code)), " ")
		require.Contains(t, got, `AlreadyExists: protocore.AlreadyExistsUpsert`)
	})

	t.Run("claims no server-assigned identity", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef(t, "{identityFields: [project, remote_id]}"), item, false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.NotContains(t, got, "AlreadyExists:")
	})

	t.Run("generates optional import fields separately", func(t *testing.T) {
		def := newDef(t, "{identityFields: [project, remote_id, region], identityFieldsOptional: [region]}")
		code, err := genResourceCode(resourceType, def, optionalItem, false)
		require.NoError(t, err)
		got := strings.Join(strings.Fields(renderCode(t, code)), " ")
		require.Contains(t, got, `IdentityFieldsOptional: []string{"region"}`)
	})

	t.Run("rejects optional import fields missing from identityFields", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFieldsOptional: [remote_id]}"), item, false)
		require.EqualError(t, err, `identityFieldsOptional requires "remote_id" to be listed in identityFields after the required fields`)
	})

	t.Run("validates optional ID fields", func(t *testing.T) {
		testValidation := func(t *testing.T, entity entityType) {
			t.Helper()
			for _, tt := range []struct {
				fields string
				err    string
			}{
				{"[]", "identityFieldsOptional must not be empty; omit it when unused"},
				{"[region, region]", `identityFieldsOptional contains duplicate field "region"`},
				{"[remote_id]", `identityFieldsOptional requires "remote_id" to be listed in identityFields after the required fields`},
			} {
				t.Run(tt.fields, func(t *testing.T) {
					def := newDef(t, "{identityFields: [project, remote_id, region], identityFieldsOptional: "+tt.fields+"}")
					if entity.IsDataSource() {
						def.Resource = nil
					}
					_, err := genResourceCode(entity, def, optionalItem, false)
					require.EqualError(t, err, tt.err)
				})
			}
		}
		t.Run("resource", func(t *testing.T) { testValidation(t, resourceType) })
		t.Run("data source", func(t *testing.T) { testValidation(t, datasourceType) })
	})

	t.Run("omitting identityFieldsOptional keeps import fields required", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef(t, "{}"), item, false)
		require.NoError(t, err)
		require.NotContains(t, renderCode(t, code), "IdentityFieldsOptional:")
	})

	t.Run("generates optional ID fields for the data source", func(t *testing.T) {
		def := newDef(t, "{identityFields: [project, remote_id, region], identityFieldsOptional: [region]}")
		def.Resource = nil
		code, err := genResourceCode(datasourceType, def, optionalItem, false)
		require.NoError(t, err)
		got := strings.Join(strings.Fields(renderCode(t, code)), " ")
		require.Contains(t, got, `IdentityFields: []string{"project", "remote_id", "region"}`)
		require.Contains(t, got, `IdentityFieldsOptional: []string{"region"}`)
		require.NotContains(t, got, "MutableIdentity:")
	})

	t.Run("infers MutableIdentity from the Update request body", func(t *testing.T) {
		ops := Operations{{ID: "Create", Type: OperationCreate}, {ID: "Update", Type: OperationUpdate}}
		for _, tt := range []struct {
			appearsIn AppearsIn
			mutable   bool
		}{
			{ops.AppearsInID("Create", OperationCreate, RequestBody), false},
			{ops.AppearsInID("Update", OperationUpdate, PathParameter), false},
			{ops.AppearsInID("Update", OperationUpdate, RequestBody), true},
		} {
			def := newDef(t, "{identityFields: [project]}")
			def.Operations = ops
			item := &Item{Properties: map[string]*Item{
				"project": {Name: "project", Type: SchemaTypeString, Required: true, IDAttribute: true, AppearsIn: tt.appearsIn},
			}}
			code, err := genResourceCode(resourceType, def, item, false)
			require.NoError(t, err)
			require.Equal(t, tt.mutable, strings.Contains(renderCode(t, code), "MutableIdentity: true"))
		}
	})

	t.Run("rejects an empty list", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFields: []}"), item, false)
		require.EqualError(t, err, "identityFields must not be empty; omit it when unused")
	})

	t.Run("rejects duplicate fields", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFields: [project, project]}"), item, false)
		require.EqualError(t, err, `identityFields contains duplicate field "project"`)
	})

	t.Run("rejects missing fields", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFields: [missing]}"), item, false)
		require.EqualError(t, err, `identityFields requires "missing" attribute in schema`)
	})

	t.Run("rejects non-string fields", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFields: [count]}"), item, false)
		require.EqualError(t, err, `identityFields requires "count" to be a string attribute, got "integer"`)
	})

	t.Run("rejects write-only fields", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(t, "{identityFields: [token]}"), item, false)
		require.EqualError(t, err, `identityFields cannot use write-only attribute "token"`)
	})
}

func TestGenNewResourceRefreshStateValidation(t *testing.T) {
	newDef := func(meta SchemaMeta) *Definition {
		return &Definition{Resource: &meta}
	}
	newItem := func(properties map[string]*Item) *Item {
		item := &Item{Properties: properties}
		setParents(item, nil)
		return item
	}

	stringItem := func() *Item {
		return newItem(map[string]*Item{
			"state": {Name: "state", Type: SchemaTypeString, Computed: true},
		})
	}

	t.Run("refreshes by default", func(t *testing.T) {
		code, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{}}, stringItem(), false)
		require.NoError(t, err)
		require.NotContains(t, renderCode(t, code), "Refresh")
	})

	t.Run("disableRefreshState skips refresh", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef(SchemaMeta{DisableRefreshState: true}), newItem(nil), false)
		require.NoError(t, err)
		require.Regexp(t, `RefreshStateDisabled:\s+true`, renderCode(t, code))
	})

	t.Run("rejects refreshState with disableRefreshState", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			DisableRefreshState: true,
			RefreshState:        &RefreshState{Delay: time.Second},
		}), stringItem(), false)
		require.EqualError(t, err, "disableRefreshState conflicts with refreshState")
	})

	t.Run("generates desired and failed values", func(t *testing.T) {
		item := newItem(map[string]*Item{
			"state": {
				Name:     "state",
				Type:     SchemaTypeString,
				Computed: true,
				Enum:     []any{"ACTIVE", "PENDING_PEER", "ERROR"},
			},
		})

		code, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE", "PENDING_PEER"},
				Failed:  []string{"ERROR"},
			},
		}), item, false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, "&protocore.RefreshStateOptions{")
		require.Contains(t, got, `Attribute: "state"`)
		require.Contains(t, got, "Desired:")
		require.Contains(t, got, `[]string{"ACTIVE", "PENDING_PEER"}`)
		require.Contains(t, got, "Failed:")
		require.Contains(t, got, `[]string{"ERROR"}`)
	})

	t.Run("generates a custom state field", func(t *testing.T) {
		item := newItem(map[string]*Item{
			"status": {Name: "status", Type: SchemaTypeString, Computed: true},
		})

		code, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "status",
			RefreshState:   &RefreshState{Desired: []string{"ACTIVE"}},
		}), item, false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, `Attribute: "status"`)
		require.Contains(t, got, "Desired:")
		require.Contains(t, got, `[]string{"ACTIVE"}`)
	})

	t.Run("rejects conditions without stateAttribute", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			RefreshState: &RefreshState{Desired: []string{"ACTIVE"}},
		}), stringItem(), false)
		require.EqualError(t, err, "stateAttribute is required")
	})

	t.Run("rejects an unknown stateAttribute", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState:   &RefreshState{Desired: []string{"ACTIVE"}},
		}), newItem(nil), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `stateAttribute "state" is not present in schema`)
	})

	t.Run("rejects configurable fields", func(t *testing.T) {
		for name, field := range map[string]*Item{
			"required": {
				Name:     "state",
				Type:     SchemaTypeString,
				Required: true,
			},
			"optional and computed": {
				Name:     "state",
				Type:     SchemaTypeString,
				Optional: true,
				Computed: true,
			},
		} {
			t.Run(name, func(t *testing.T) {
				item := newItem(map[string]*Item{"state": field})
				_, err := genResourceCode(resourceType, newDef(SchemaMeta{
					StateAttribute: "state",
					RefreshState:   &RefreshState{Desired: []string{"ACTIVE"}},
				}), item, false)
				require.EqualError(t, err, `stateAttribute "state" must be computed-only`)
			})
		}
	})

	t.Run("rejects an unused stateAttribute", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
		}), stringItem(), false)
		require.EqualError(t, err, "stateAttribute requires refreshState.desired or deleteState.desired")
	})

	t.Run("rejects a condition without desired values", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState:   &RefreshState{Failed: []string{"ERROR"}},
		}), stringItem(), false)
		require.EqualError(t, err, "refreshState.failed requires refreshState.desired")
	})

	t.Run("rejects an empty desired list", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			RefreshState: &RefreshState{Desired: []string{}},
		}), stringItem(), false)
		require.EqualError(t, err, "refreshState.desired must not be empty; omit refreshState")
	})

	t.Run("rejects an explicitly empty failed list", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE"},
				Failed:  []string{},
			},
		}), stringItem(), false)
		require.EqualError(t, err, "refreshState.failed must not be empty")
	})

	t.Run("rejects desired and failed values outside the field enum", func(t *testing.T) {
		item := newItem(map[string]*Item{
			"state": {
				Name:     "state",
				Type:     SchemaTypeString,
				Computed: true,
				Enum:     []any{"ACTIVE", "APPROVED"},
			},
		})

		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState:   &RefreshState{Desired: []string{"PENDING"}},
		}), item, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `refreshState.desired: "state"`)
		require.Contains(t, err.Error(), `value "PENDING" is not allowed`)

		_, err = genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE"},
				Failed:  []string{"ERROR"},
			},
		}), item, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `refreshState.failed: "state"`)
		require.Contains(t, err.Error(), `value "ERROR" is not allowed`)
	})

	t.Run("rejects duplicate and overlapping values", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState:   &RefreshState{Desired: []string{"ACTIVE", "ACTIVE"}},
		}), stringItem(), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `duplicate value "ACTIVE"`)

		_, err = genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE"},
				Failed:  []string{"ERROR", "ERROR"},
			},
		}), stringItem(), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `duplicate value "ERROR"`)

		_, err = genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE"},
				Failed:  []string{"ACTIVE"},
			},
		}), stringItem(), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `value "ACTIVE" cannot be both refreshState.desired and refreshState.failed`)
	})

	t.Run("compares enum values via fmt.Sprint so non-string enums match string desired", func(t *testing.T) {
		// Mirrors protocore.Equal's runtime comparison: fmt.Sprint(7) == "7".
		item := newItem(map[string]*Item{
			"state": {
				Name:     "state",
				Type:     SchemaTypeInteger,
				Computed: true,
				Enum:     []any{1, 7, 42},
			},
		})

		code, err := genResourceCode(resourceType, newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"7"},
				Failed:  []string{"42"},
			},
		}), item, false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, "Desired:")
		require.Contains(t, got, `[]string{"7"}`)
		require.Contains(t, got, "Failed:")
		require.Contains(t, got, `[]string{"42"}`)
	})

	t.Run("generates refreshState delay", func(t *testing.T) {
		def := newDef(SchemaMeta{
			StateAttribute: "state",
			RefreshState: &RefreshState{
				Desired: []string{"ACTIVE"},
				Delay:   15 * time.Second,
			},
		})

		code, err := genResourceCode(resourceType, def, stringItem(), false)
		require.NoError(t, err)
		require.Regexp(t, `Delay:\s+protocore.MustParseDuration\("15s"\)`, renderCode(t, code))
	})

	t.Run("emits alreadyExists", func(t *testing.T) {
		code, err := genResourceCode(resourceType, &Definition{
			Resource: &SchemaMeta{AlreadyExists: AlreadyExistsAdopt},
		}, stringItem(), false)
		require.NoError(t, err)
		require.Regexp(t, `AlreadyExists:\s+protocore.AlreadyExistsAdopt`, renderCode(t, code))
	})

	t.Run("rejects invalid alreadyExists", func(t *testing.T) {
		_, err := genResourceCode(resourceType, &Definition{
			Resource: &SchemaMeta{
				AlreadyExists: AlreadyExists("yes"),
			},
		}, stringItem(), false)
		require.EqualError(t, err, `alreadyExists must be "conflict", "adopt" or "upsert", got "yes"`)
	})
}

func TestSchemaMetaRefreshStateYAML(t *testing.T) {
	decode := func(t *testing.T, source string) (*Definition, error) {
		t.Helper()
		var def Definition
		decoder := yaml.NewDecoder(strings.NewReader(source))
		decoder.KnownFields(true)
		return &def, decoder.Decode(&def)
	}

	t.Run("omitted", func(t *testing.T) {
		def, err := decode(t, "resource: {}\n")
		require.NoError(t, err)
		require.Nil(t, def.Resource.RefreshState)
		require.Nil(t, def.Resource.DeleteState)
		require.Empty(t, def.Resource.StateAttribute)
	})

	t.Run("disableRefreshState", func(t *testing.T) {
		def, err := decode(t, "resource:\n  disableRefreshState: true\n")
		require.NoError(t, err)
		require.True(t, def.Resource.DisableRefreshState)
		require.Nil(t, def.Resource.RefreshState)
	})

	t.Run("rejects refreshState true", func(t *testing.T) {
		_, err := decode(t, "resource:\n  refreshState: true\n")
		require.Error(t, err)
	})

	t.Run("refreshState block", func(t *testing.T) {
		def, err := decode(t, "resource:\n  stateAttribute: state\n  refreshState:\n    desired: [ACTIVE]\n    failed: [ERROR]\n")
		require.NoError(t, err)
		require.Equal(t, "state", def.Resource.StateAttribute)
		require.Equal(t, []string{"ACTIVE"}, def.Resource.RefreshState.Desired)
		require.Equal(t, []string{"ERROR"}, def.Resource.RefreshState.Failed)
	})

	t.Run("refreshState block with delay", func(t *testing.T) {
		def, err := decode(t, "resource:\n  stateAttribute: state\n  refreshState:\n    desired: [a]\n    delay: 1s\n")
		require.NoError(t, err)
		require.Equal(t, time.Second, def.Resource.RefreshState.Delay)
	})

	t.Run("rejects an unknown key", func(t *testing.T) {
		_, err := decode(t, "resource:\n  stateAttribute: state\n  refreshState:\n    desired: [ACTIVE]\n    faild: [ERROR]\n")
		require.ErrorContains(t, err, "line 5: field faild not found")
	})

	t.Run("resolves an alias", func(t *testing.T) {
		def, err := decode(t, "resource:\n  stateAttribute: state\n  refreshState: &wait\n    desired: [ACTIVE]\n  deleteState: *wait\n")
		require.NoError(t, err)
		require.Equal(t, []string{"ACTIVE"}, def.Resource.DeleteState.Desired)
	})

	t.Run("deleteState true", func(t *testing.T) {
		def, err := decode(t, "resource:\n  deleteState: true\n")
		require.NoError(t, err)
		require.NotNil(t, def.Resource.DeleteState)
		require.Empty(t, def.Resource.DeleteState.Desired)
	})

	t.Run("custom state field", func(t *testing.T) {
		def, err := decode(t, "resource:\n  stateAttribute: status\n  refreshState:\n    desired: [ACTIVE]\n")
		require.NoError(t, err)
		require.Equal(t, "status", def.Resource.StateAttribute)
	})
}

func TestGenNewResourceDeleteStateValidation(t *testing.T) {
	stringItem := func() *Item {
		return &Item{Properties: map[string]*Item{"state": {Name: "state", Type: SchemaTypeString}}}
	}
	enumItem := func(vals ...any) *Item {
		return &Item{Properties: map[string]*Item{
			"state": {Name: "state", Type: SchemaTypeString, Enum: vals},
		}}
	}
	newDef := func(desired []string) *Definition {
		meta := SchemaMeta{DeleteState: &DeleteState{Desired: desired}}
		if len(desired) > 0 {
			meta.StateAttribute = "state"
		}
		return &Definition{Resource: &meta}
	}

	t.Run("desired conditions generate the poller", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef([]string{"DELETED"}), stringItem(), false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, "DeleteStateOptions{")
		require.Contains(t, got, `Attribute: "state"`)
		require.Contains(t, got, `[]string{"DELETED"}`)
	})

	t.Run("deleteState true enables the poller (404-only)", func(t *testing.T) {
		code, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{DeleteState: &DeleteState{}}}, stringItem(), false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, "&protocore.DeleteStateOptions{}")
		require.NotContains(t, got, "Desired:")
	})

	t.Run("an absent config disables the poller", func(t *testing.T) {
		code, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{}}, stringItem(), false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.NotContains(t, got, "DeleteStateOptions")
	})

	t.Run("accepts a desired value that is in the field's enum", func(t *testing.T) {
		code, err := genResourceCode(resourceType, newDef([]string{"DELETED"}), enumItem("ACTIVE", "DELETING", "DELETED"), false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, `[]string{"DELETED"}`)
	})

	t.Run("rejects a desired value outside the field's enum", func(t *testing.T) {
		_, err := genResourceCode(resourceType, newDef([]string{"deleted"}), enumItem("active", "creating", "deleting"), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `deleteState.desired: "state"`)
		require.Contains(t, err.Error(), `value "deleted" is not allowed`)
	})

	t.Run("rejects a stateAttribute that does not exist in the schema", func(t *testing.T) {
		_, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{
			StateAttribute: "missing",
			DeleteState:    &DeleteState{Desired: []string{"DELETED"}},
		}}, stringItem(), false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `stateAttribute "missing" is not present in schema`)
	})

	t.Run("rejects delete values without stateAttribute", func(t *testing.T) {
		_, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{
			DeleteState: &DeleteState{Desired: []string{"DELETED"}},
		}}, stringItem(), false)
		require.EqualError(t, err, "stateAttribute is required")
	})

	t.Run("rejects an empty desired list", func(t *testing.T) {
		_, err := genResourceCode(resourceType, &Definition{Resource: &SchemaMeta{
			DeleteState: &DeleteState{Desired: []string{}},
		}}, stringItem(), false)
		require.EqualError(t, err, "deleteState.desired must not be empty; use deleteState: true")
	})
}

func TestGenNewResourceRequireServiceReady(t *testing.T) {
	// serviceItem returns an item with the two attributes the runtime check
	// consumes (project, service_name). Anything else the individual test
	// case wants to add is merged in on top.
	serviceItem := func(extra map[string]*Item) *Item {
		props := map[string]*Item{
			"project":      {Name: "project", Type: SchemaTypeString, Required: true},
			"service_name": {Name: "service_name", Type: SchemaTypeString, Required: true},
		}
		for k, v := range extra {
			props[k] = v
		}
		item := &Item{Properties: props}
		setParents(item, nil)
		return item
	}

	t.Run("resource emits the option when both service fields are present", func(t *testing.T) {
		def := &Definition{Resource: &SchemaMeta{}, RequireServiceReady: []string{"kafka"}}
		code, err := genResourceCode(resourceType, def, serviceItem(nil), false)
		require.NoError(t, err)
		require.Contains(t, renderCode(t, code), `RequireServiceReady: []string{"kafka"}`)
	})

	t.Run("datasource emits the option when both service fields are present", func(t *testing.T) {
		def := &Definition{Datasource: &SchemaMeta{}, RequireServiceReady: []string{"pg"}}
		code, err := genResourceCode(datasourceType, def, serviceItem(nil), false)
		require.NoError(t, err)
		require.Contains(t, renderCode(t, code), `RequireServiceReady: []string{"pg"}`)
	})

	t.Run("resource emits multiple service types", func(t *testing.T) {
		def := &Definition{Resource: &SchemaMeta{}, RequireServiceReady: []string{"kafka", "kafka_connect"}}
		code, err := genResourceCode(resourceType, def, serviceItem(nil), false)
		require.NoError(t, err)
		require.Contains(t, renderCode(t, code), `RequireServiceReady: []string{"kafka", "kafka_connect"}`)
	})

	t.Run("omitted when the field is empty", func(t *testing.T) {
		def := &Definition{Datasource: &SchemaMeta{}}
		code, err := genResourceCode(datasourceType, def, serviceItem(nil), false)
		require.NoError(t, err)
		require.NotContains(t, renderCode(t, code), "RequireServiceReady")
	})

	t.Run("rejects missing project", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{
			"service_name": {Name: "service_name", Type: SchemaTypeString, Required: true},
		}}
		setParents(item, nil)
		def := &Definition{Datasource: &SchemaMeta{}, RequireServiceReady: []string{"kafka"}}
		_, err := genResourceCode(datasourceType, def, item, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `requireServiceReady requires "project" attribute in schema`)
	})

	t.Run("rejects missing service_name", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{
			"project": {Name: "project", Type: SchemaTypeString, Required: true},
		}}
		setParents(item, nil)
		def := &Definition{Datasource: &SchemaMeta{}, RequireServiceReady: []string{"kafka"}}
		_, err := genResourceCode(datasourceType, def, item, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `requireServiceReady requires "service_name" attribute in schema`)
	})

	t.Run("rejects a non-string service_name", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{
			"project":      {Name: "project", Type: SchemaTypeString, Required: true},
			"service_name": {Name: "service_name", Type: SchemaTypeInteger, Required: true},
		}}
		setParents(item, nil)
		def := &Definition{Datasource: &SchemaMeta{}, RequireServiceReady: []string{"kafka"}}
		_, err := genResourceCode(datasourceType, def, item, false)
		require.Error(t, err)
		require.Contains(t, err.Error(), `requireServiceReady requires "service_name" to be a string attribute`)
	})
}

func TestGenNewResourceValidateUserConfig(t *testing.T) {
	item := &Item{Properties: map[string]*Item{}}

	t.Run("resource validates the user config blocks", func(t *testing.T) {
		def := &Definition{Resource: &SchemaMeta{}, UserConfigDiscriminator: "endpoint_type"}
		code, err := genResourceCode(resourceType, def, item, false)
		require.NoError(t, err)
		require.Contains(t, renderCode(t, code), `ValidateConfig: modifiers.ValidateUserConfig("endpoint_type")`)
	})

	t.Run("datasource doesn't", func(t *testing.T) {
		def := &Definition{Datasource: &SchemaMeta{}, UserConfigDiscriminator: "endpoint_type"}
		code, err := genResourceCode(datasourceType, def, item, false)
		require.NoError(t, err)
		require.NotContains(t, renderCode(t, code), "ValidateConfig")
	})

	t.Run("rejects validateConfig", func(t *testing.T) {
		def := &Definition{Resource: &SchemaMeta{ValidateConfig: true}, UserConfigDiscriminator: "endpoint_type"}
		_, err := genResourceCode(resourceType, def, item, false)
		require.EqualError(t, err, "validateConfig: call modifiers.ValidateUserConfig from it, userConfigDiscriminator can't set it")
	})
}

func TestGenNewResourceRequireUserConfig(t *testing.T) {
	t.Parallel()

	datadogBlock := func(required bool) *Item {
		props := map[string]*Item{
			"site": {Name: "site", Type: SchemaTypeString},
		}
		if required {
			props["api_key"] = &Item{Name: "api_key", Type: SchemaTypeString, Required: true}
		}
		return &Item{
			Name:           "datadog_user_config",
			Type:           SchemaTypeObject,
			UserConfigType: "datadog",
			Properties:     props,
		}
	}

	t.Run("sets ModifyPlan for required user config types", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{"datadog_user_config": datadogBlock(true)}}
		setParents(item, nil)
		def := &Definition{Resource: &SchemaMeta{}, UserConfigDiscriminator: "endpoint_type"}
		code, err := genResourceCode(resourceType, def, item, false)
		require.NoError(t, err)
		got := renderCode(t, code)
		require.Contains(t, got, "ModifyPlan:")
		require.Contains(t, got, `modifiers.RequireUserConfig("endpoint_type", "datadog")`)
	})

	t.Run("no ModifyPlan without required options", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{"datadog_user_config": datadogBlock(false)}}
		setParents(item, nil)
		def := &Definition{Resource: &SchemaMeta{}, UserConfigDiscriminator: "endpoint_type"}
		code, err := genResourceCode(resourceType, def, item, false)
		require.NoError(t, err)
		require.NotContains(t, renderCode(t, code), "ModifyPlan:")
	})

	t.Run("rejects modifyPlan with required user config types", func(t *testing.T) {
		item := &Item{Properties: map[string]*Item{"datadog_user_config": datadogBlock(true)}}
		setParents(item, nil)
		def := &Definition{Resource: &SchemaMeta{ModifyPlan: true}, UserConfigDiscriminator: "endpoint_type"}
		_, err := genResourceCode(resourceType, def, item, false)
		require.EqualError(t, err, "modifyPlan: userConfigDiscriminator sets it to modifiers.RequireUserConfig for datadog")
	})
}

func TestFixedValues(t *testing.T) {
	t.Parallel()

	request := &OASchema{Properties: map[string]*OASchema{
		"cloud_provider": {Type: SchemaTypeString, Enum: []any{"aws", "azure"}},
		"display_name":   {Type: SchemaTypeString},
		"node_count":     {Type: SchemaTypeInteger},
	}}
	item := &Item{Properties: map[string]*Item{
		"cloud_provider": {Name: "cloud_provider", JSONName: "cloud_provider", Type: SchemaTypeString, Computed: true},
		"display_name":   {Name: "display_name", JSONName: "display_name", Type: SchemaTypeString, Optional: true},
	}}
	op := func(typ OperationType, values map[string]string) *Operation {
		return &Operation{ID: "CustomCloudEnvironmentCreate", Type: typ, Request: request, FixedValues: values}
	}

	t.Run("renders sorted key-value pairs", func(t *testing.T) {
		code := fixedValuesArg(map[string]string{"cloud_provider": "azure", "a": "b"})
		require.Contains(t, renderCode(t, jen.Var().Id("_").Op("=").Add(code)), `modifiers.SetFixedValues(map[string]string{
	"a":              "b",
	"cloud_provider": "azure",
})`)
		require.Nil(t, fixedValuesArg(nil))
	})

	t.Run("accepts a computed-only or removed request field within its enum", func(t *testing.T) {
		require.NoError(t, validateFixedValues(item, op(OperationCreate, map[string]string{"cloud_provider": "azure"})))
		require.NoError(t, validateFixedValues(&Item{}, op(OperationCreate, map[string]string{"cloud_provider": "azure"})))
	})

	cases := []struct {
		name   string
		typ    OperationType
		values map[string]string
		errMsg string
	}{
		{"rejects update operations", OperationUpdate, map[string]string{"cloud_provider": "azure"}, "only supported on create operations"},
		{"rejects unknown fields", OperationCreate, map[string]string{"region": "x"}, `"region" is not in the request body`},
		{"rejects non-string fields", OperationCreate, map[string]string{"node_count": "3"}, `"node_count" must be a string, got "integer"`},
		{"rejects values outside the enum", OperationCreate, map[string]string{"cloud_provider": "azur"}, `value "azur" is not one of`},
		{"rejects fields the user can set", OperationCreate, map[string]string{"display_name": "x"}, `"display_name" must be computed-only or removed from the schema`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.ErrorContains(t, validateFixedValues(item, op(c.typ, c.values)), c.errMsg)
		})
	}
}

func renderCode(t *testing.T, code ...jen.Code) string {
	t.Helper()

	file := jen.NewFile("projectvpc")
	for _, c := range code {
		file.Add(c)
	}

	var buf bytes.Buffer
	require.NoError(t, file.Render(&buf))

	return buf.String()
}

// genResourceCode joins the view and the Terraform options of genNewResource.
func genResourceCode(entity entityType, def *Definition, item *Item, hasConfigValidators bool) (jen.Code, error) {
	view, options, err := genNewResource(entity, def, item, hasConfigValidators)
	if err != nil {
		return nil, err
	}
	return jen.Add(view, jen.Line(), options), nil
}

func TestGenRegistry(t *testing.T) {
	t.Parallel()

	definitions := []*Definition{
		{typeName: "aiven_pg_user", Resource: &SchemaMeta{}, Datasource: &SchemaMeta{}},
		{typeName: "aiven_kafka_topic", Resource: &SchemaMeta{}},
		{typeName: "aiven_organization_address", Datasource: &SchemaMeta{}},
	}

	var buf bytes.Buffer
	require.NoError(t, genRegistry(definitions).Render(&buf))
	got := buf.String()

	require.Contains(t, got, "package registry")
	require.NotContains(t, got, "/tf\"", "the registry must not import a tf package")

	var order []string
	for line := range strings.SplitSeq(got, "\n") {
		if strings.Contains(line, ".Resource,") || strings.Contains(line, ".DataSource,") {
			order = append(order, strings.TrimSpace(line))
		}
	}
	require.Equal(t, []string{
		"kafkatopic.Resource,",
		"organizationaddress.DataSource,",
		"pguser.Resource,",
		"pguser.DataSource,",
	}, order)
}
