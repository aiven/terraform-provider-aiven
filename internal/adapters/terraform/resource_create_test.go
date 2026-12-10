package terraform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceIdentityCreateCheckpoint(t *testing.T) {
	ctx := t.Context()
	state := tfsdk.State{Schema: schema.Schema{
		Attributes: map[string]schema.Attribute{"id": schema.StringAttribute{Computed: true}},
		Blocks: map[string]schema.Block{"timeouts": schema.SingleNestedBlock{Attributes: map[string]schema.Attribute{
			"create": schema.StringAttribute{Optional: true},
		}}},
	}}
	state.Raw = tftypes.NewValue(state.Schema.Type().TerraformType(ctx), nil)
	require.False(t, state.SetAttribute(ctx, path.Root("id"), types.StringUnknown()).HasError())
	opts := ResourceOptions{
		Resource: &protocore.Resource{
			IdentityFields: []string{"id"},
			Schema: &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
				"id": {Type: protocore.SchemaTypeString, Computed: true},
				"timeouts": {Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
					"create": {Type: protocore.SchemaTypeString},
				}},
			}},
			Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error { return d.SetID("created") },
			Read: func(context.Context, avngen.Client, protocore.ResourceData) error {
				return errors.New("readiness check failed")
			},
			RefreshState: &protocore.RefreshStateOptions{},
		},
	}
	r := NewResource(opts)
	r.(*resourceAdapter).hub = protocore.New(nil, &protocore.Cache{})
	var identitySchema resource.IdentitySchemaResponse
	r.(resource.ResourceWithIdentity).IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &identitySchema)
	for _, tc := range []struct {
		name     string
		identity *tfsdk.ResourceIdentity
	}{
		{"without identity protocol", nil},
		{"with identity protocol", &tfsdk.ResourceIdentity{
			Schema: identitySchema.IdentitySchema,
			Raw:    tftypes.NewValue(identitySchema.IdentitySchema.Type().TerraformType(ctx), nil),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := resource.CreateRequest{
				Plan:   tfsdk.Plan(state),
				Config: tfsdk.Config(state),
			}
			rsp := resource.CreateResponse{State: tfsdk.State{Schema: state.Schema}, Identity: tc.identity}
			r.Create(ctx, req, &rsp)
			require.True(t, rsp.Diagnostics.HasError())
			require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), "readiness check failed")
			var id types.String
			require.False(t, rsp.State.GetAttribute(ctx, path.Root("id"), &id).HasError())
			require.Equal(t, "created", id.ValueString())
			if rsp.Identity != nil {
				require.False(t, rsp.Identity.GetAttribute(ctx, path.Root("id"), &id).HasError())
				require.Equal(t, "created", id.ValueString())
			}
		})
	}
}

func TestResourceAdapterCreatePreservesStateAfterRefreshError(t *testing.T) {
	schema := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":        {Type: protocore.SchemaTypeString, Computed: true},
			"name":      {Type: protocore.SchemaTypeString},
			"project":   {Type: protocore.SchemaTypeString},
			"server_id": {Type: protocore.SchemaTypeString, Computed: true},
			"state":     {Type: protocore.SchemaTypeString, Computed: true},
			"timeouts": {
				Type: protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{
					"create": {Type: protocore.SchemaTypeString},
				},
			},
		},
	}

	refreshError := errors.New("refresh failed")
	alreadyExistsError := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}
	tests := []struct {
		name             string
		idFields         []string
		idFieldsOptional []string
		plan             map[string]any
		createID         string
		createError      error
		readID           []string
		readState        string
		readError        error
		refreshState     *protocore.RefreshStateOptions
		alreadyExists    protocore.AlreadyExists
		wantError        bool
		wantID           string
	}{
		{
			name:      "keeps an ID set by Create",
			idFields:  []string{"server_id"},
			plan:      map[string]any{"name": "example"},
			createID:  "created-id",
			readError: refreshError,
			wantError: true,
			wantID:    "created-id",
		},
		{
			name:      "builds a composite ID from known plan fields",
			idFields:  []string{"project", "name"},
			plan:      map[string]any{"project": "project", "name": "example"},
			readError: refreshError,
			wantError: true,
			wantID:    "project/example",
		},
		{
			name:             "omits an unset optional ID suffix",
			idFields:         []string{"project", "name", "server_id"},
			idFieldsOptional: []string{"name", "server_id"},
			plan:             map[string]any{"project": "project", "name": "example"},
			readError:        refreshError,
			wantError:        true,
			wantID:           "project/example",
		},
		{
			name:             "omits all optional ID fields",
			idFields:         []string{"project", "name", "server_id"},
			idFieldsOptional: []string{"name", "server_id"},
			plan:             map[string]any{"project": "project"},
			readError:        refreshError,
			wantError:        true,
			wantID:           "project",
		},
		{
			name:             "does not save state with a gap in optional ID fields",
			idFields:         []string{"project", "name", "server_id"},
			idFieldsOptional: []string{"name", "server_id"},
			plan:             map[string]any{"project": "project", "server_id": "server-id"},
			readError:        refreshError,
			wantError:        true,
		},
		{
			name:      "does not save state without a complete ID",
			idFields:  []string{"project", "server_id"},
			plan:      map[string]any{"project": "project"},
			readError: refreshError,
			wantError: true,
		},
		{
			name:      "keeps an ID learned by Read before refresh fails",
			idFields:  []string{"project", "server_id"},
			plan:      map[string]any{"project": "project"},
			readID:    []string{"project", "server-id"},
			readState: "ERROR",
			wantError: true,
			wantID:    "project/server-id",
			refreshState: &protocore.RefreshStateOptions{
				Attribute: "state",
				Desired:   []string{"ACTIVE"},
				Failed:    []string{"ERROR"},
			},
		},
		{
			name:        "keeps an ID set by a failed Create",
			idFields:    []string{"server_id"},
			plan:        map[string]any{"name": "example"},
			createID:    "created-id",
			createError: errors.New("wait failed"),
			wantError:   true,
			wantID:      "created-id",
		},
		{
			name:          "does not save state when an adopting Create fails after setting the ID",
			idFields:      []string{"server_id"},
			plan:          map[string]any{"name": "example"},
			createID:      "created-id",
			createError:   errors.New("wait failed"),
			alreadyExists: protocore.AlreadyExistsAdopt,
			wantError:     true,
		},
		{
			name:        "does not save state when Create fails without an ID",
			idFields:    []string{"project", "name"},
			plan:        map[string]any{"project": "project", "name": "example"},
			createError: errors.New("create failed"),
			wantError:   true,
		},
		{
			name:          "does not save state when adoption fails",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   alreadyExistsError,
			readError:     refreshError,
			alreadyExists: protocore.AlreadyExistsAdopt,
			wantError:     true,
		},
		{
			name:          "saves state when adoption succeeds",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   alreadyExistsError,
			readID:        []string{"project", "example"},
			alreadyExists: protocore.AlreadyExistsAdopt,
			wantID:        "project/example",
		},
		{
			name:          "adopts on any 409",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   avngen.Error{Status: http.StatusConflict, Message: "in progress"},
			readID:        []string{"project", "example"},
			alreadyExists: protocore.AlreadyExistsAdopt,
			wantID:        "project/example",
		},
		{
			name:          "does not save state when an adopting Create fails to refresh",
			idFields:      []string{"project", "server_id"},
			plan:          map[string]any{"project": "project"},
			createID:      "created-id",
			readID:        []string{"project", "server-id"},
			readError:     refreshError,
			alreadyExists: protocore.AlreadyExistsAdopt,
			wantError:     true,
		},
		{
			name:          "does not save state when an upserting Create fails after setting the ID",
			idFields:      []string{"server_id"},
			plan:          map[string]any{"name": "example"},
			createID:      "created-id",
			createError:   errors.New("wait failed"),
			alreadyExists: protocore.AlreadyExistsUpsert,
			wantError:     true,
		},
		{
			name:          "fails an upserting Create on 409",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   avngen.Error{Status: http.StatusConflict, Message: "incompatible schema"},
			readID:        []string{"project", "example"},
			alreadyExists: protocore.AlreadyExistsUpsert,
			wantError:     true,
		},
		{
			name:          "does not save state when an upserting Create fails to refresh",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			readError:     refreshError,
			alreadyExists: protocore.AlreadyExistsUpsert,
			wantError:     true,
		},
		{
			name:          "does not save state when an already existing resource fails to refresh",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   alreadyExistsError,
			readError:     refreshError,
			alreadyExists: protocore.AlreadyExistsConflict,
			wantError:     true,
		},
		{
			name:          "saves state when an already existing resource refreshes",
			idFields:      []string{"project", "name"},
			plan:          map[string]any{"project": "project", "name": "example"},
			createError:   alreadyExistsError,
			readID:        []string{"project", "example"},
			alreadyExists: protocore.AlreadyExistsConflict,
			wantID:        "project/example",
		},
		{
			name:      "keeps the checkpoint when a failed Read changes the data",
			idFields:  []string{"project", "name"},
			plan:      map[string]any{"project": "project", "name": "example"},
			readID:    []string{"project", "changed"},
			readError: refreshError,
			wantError: true,
			wantID:    "project/example",
		},
		{
			name:        "fails on 409 without adoption",
			idFields:    []string{"project", "name"},
			plan:        map[string]any{"project": "project", "name": "example"},
			createError: alreadyExistsError,
			wantError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := toTFValue(schema, tt.plan)
			require.NoError(t, err)
			refreshState := tt.refreshState
			if refreshState == nil {
				refreshState = &protocore.RefreshStateOptions{}
			}
			var conflict *protocore.ConflictOptions
			if tt.alreadyExists == protocore.AlreadyExistsConflict {
				conflict = &protocore.ConflictOptions{
					Parent: []string{"project"},
					Keys:   []string{"name"},
					Load: func(context.Context, avngen.Client, protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
						return func(protocore.ResourceData) bool { return false }, nil
					},
				}
			}

			a := &resourceAdapter{
				resource: ResourceOptions{
					Resource: &protocore.Resource{
						TypeName:               "aiven_test_create_" + strings.ReplaceAll(tt.name, " ", "_"),
						Schema:                 schema,
						IdentityFields:         tt.idFields,
						IdentityFieldsOptional: tt.idFieldsOptional,
						RefreshState:           refreshState,
						AlreadyExists:          tt.alreadyExists,
						Conflict:               conflict,
						Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
							if tt.createID != "" {
								if err := d.SetID(tt.createID); err != nil {
									return err
								}
							}
							return tt.createError
						},
						Read: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
							if tt.readID != nil {
								if err := d.SetID(tt.readID...); err != nil {
									return err
								}
							}
							if tt.readState != "" {
								if err := d.Set("state", tt.readState); err != nil {
									return err
								}
							}
							return tt.readError
						},
					},
				},
			}
			a.hub = protocore.New(nil, &protocore.Cache{})
			req := resource.CreateRequest{
				Plan:   tfsdk.Plan{Raw: raw},
				Config: tfsdk.Config{Raw: raw},
			}
			rsp := resource.CreateResponse{
				State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)},
			}

			a.Create(t.Context(), req, &rsp)

			require.Equal(t, tt.wantError, rsp.Diagnostics.HasError())
			if tt.wantID == "" {
				require.True(t, rsp.State.Raw.IsNull())
				return
			}

			require.False(t, rsp.State.Raw.IsNull())
			state, err := fromTFValue(schema, rsp.State.Raw, false)
			require.NoError(t, err)
			require.Equal(t, tt.wantID, state["id"])
		})
	}
}

func TestResourceAdapterCreateConflictAlreadyExists(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	alreadyExists := avngen.Error{Status: http.StatusConflict, Message: "resource already exists"}
	otherConflict := avngen.Error{Status: http.StatusConflict, Message: "in progress"}

	for _, tt := range []struct {
		name      string
		project   string
		resName   string
		createErr error
		wantError bool
	}{
		{name: "already_exists", project: "p1", resName: "exists", createErr: alreadyExists},
		{name: "other_conflict", project: "p2", resName: "busy", createErr: otherConflict, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			plan := map[string]any{"project": tt.project, "name": tt.resName}
			raw, err := toTFValue(schema, plan)
			require.NoError(t, err)

			conflict := &protocore.ConflictOptions{
				Parent: []string{"project"},
				Keys:   []string{"name"},
				Load: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
					return func(protocore.ResourceData) bool { return false }, nil
				},
			}

			createCalled := false
			a := &resourceAdapter{
				resource: ResourceOptions{
					Resource: &protocore.Resource{
						TypeName:       "aiven_test_conflict_exists_" + tt.name,
						Schema:         schema,
						IdentityFields: []string{"project", "name"},
						AlreadyExists:  protocore.AlreadyExistsConflict,
						RefreshState:   &protocore.RefreshStateOptions{},
						Conflict:       conflict,
						Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
							createCalled = true
							if tt.createErr != nil {
								return tt.createErr
							}
							return d.SetID(tt.project, tt.resName)
						},
						Read: func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
					},
				},
			}
			a.hub = protocore.New(nil, &protocore.Cache{})

			req := resource.CreateRequest{Plan: tfsdk.Plan{Raw: raw}, Config: tfsdk.Config{Raw: raw}}
			rsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}
			a.Create(t.Context(), req, &rsp)

			require.Equal(t, tt.wantError, rsp.Diagnostics.HasError())
			require.True(t, createCalled)
		})
	}
}

func TestResourceAdapterCreateConflict(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	plan := map[string]any{"project": "p1", "name": "taken"}
	raw, err := toTFValue(schema, plan)
	require.NoError(t, err)

	createCalled := false
	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test_conflict",
				Schema:         schema,
				IdentityFields: []string{"project", "name"},
				AlreadyExists:  protocore.AlreadyExistsConflict,
				RefreshState:   &protocore.RefreshStateOptions{},
				Conflict: &protocore.ConflictOptions{
					Parent: []string{"project"},
					Keys:   []string{"name"},
					Load: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
						return func(d protocore.ResourceData) bool {
							return fmt.Sprint(d.Get("name")) == "taken"
						}, nil
					},
				},
				Create: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
					createCalled = true
					return nil
				},
				Read: func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
			},
		},
	}
	a.hub = protocore.New(nil, &protocore.Cache{})

	req := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: raw},
		Config: tfsdk.Config{Raw: raw},
	}
	rsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}

	a.Create(t.Context(), req, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	require.False(t, createCalled)
	require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), "already exists")
}

func TestResourceAdapterCreateReleasesConflictOnFailure(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	plan := map[string]any{"project": "p1", "name": "new"}
	raw, err := toTFValue(schema, plan)
	require.NoError(t, err)

	createErr := errors.New("create failed")
	createCalls := 0
	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test_conflict_release",
				Schema:         schema,
				IdentityFields: []string{"project", "name"},
				AlreadyExists:  protocore.AlreadyExistsConflict,
				Conflict: &protocore.ConflictOptions{
					Parent: []string{"project"},
					Keys:   []string{"name"},
					Load: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
						return func(protocore.ResourceData) bool { return false }, nil
					},
				},
				Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
					createCalls++
					if createCalls == 1 {
						return createErr
					}
					return d.SetID("p1", "new")
				},
			},
		},
	}
	a.hub = protocore.New(nil, &protocore.Cache{})

	req := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: raw},
		Config: tfsdk.Config{Raw: raw},
	}

	rsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}
	a.Create(t.Context(), req, &rsp)
	require.True(t, rsp.Diagnostics.HasError())
	require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), createErr.Error())

	rsp = resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}
	a.Create(t.Context(), req, &rsp)
	require.False(t, rsp.Diagnostics.HasError())
	require.Equal(t, 2, createCalls)
}

func TestResourceAdapterCreateKeepsConflictWhenTainted(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	raw, err := toTFValue(schema, map[string]any{"project": "p1", "name": "tainted"})
	require.NoError(t, err)

	createCalls := 0
	a := &resourceAdapter{
		resource: ResourceOptions{
			Resource: &protocore.Resource{
				TypeName:       "aiven_test_conflict_tainted",
				Schema:         schema,
				IdentityFields: []string{"project", "name"},
				AlreadyExists:  protocore.AlreadyExistsConflict,
				RefreshState:   &protocore.RefreshStateOptions{},
				Conflict: &protocore.ConflictOptions{
					Parent: []string{"project"},
					Keys:   []string{"name"},
					Load: func(context.Context, avngen.Client, protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
						return func(protocore.ResourceData) bool { return false }, nil
					},
				},
				Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
					createCalls++
					if err := d.SetID("p1", "tainted"); err != nil {
						return err
					}
					return errors.New("wait failed")
				},
				Read: func(context.Context, avngen.Client, protocore.ResourceData) error { return nil },
			},
		},
	}
	a.hub = protocore.New(nil, &protocore.Cache{})
	req := resource.CreateRequest{Plan: tfsdk.Plan{Raw: raw}, Config: tfsdk.Config{Raw: raw}}

	rsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}
	a.Create(t.Context(), req, &rsp)
	require.True(t, rsp.Diagnostics.HasError())
	require.False(t, rsp.State.Raw.IsNull(), "saves the tainted resource")

	rsp = resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(raw.Type(), nil)}}
	a.Create(t.Context(), req, &rsp)
	require.True(t, rsp.Diagnostics.HasError())
	require.Contains(t, rsp.Diagnostics.Errors()[0].Detail(), protocore.ErrConflict.Error())
	require.Equal(t, 1, createCalls, "the tainted resource keeps its keys")
}
