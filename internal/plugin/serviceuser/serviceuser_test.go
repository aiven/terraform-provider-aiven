package serviceuser_test

import (
	"context"
	"maps"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/serviceuser"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func schemaInternal() *protocore.Schema {
	return &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":                  {Type: protocore.SchemaTypeString, Computed: true},
			"project":             {Type: protocore.SchemaTypeString},
			"service_name":        {Type: protocore.SchemaTypeString},
			"username":            {Type: protocore.SchemaTypeString},
			"password":            {Type: protocore.SchemaTypeString, Computed: true, ZeroNotAllowed: true},
			"password_wo":         {Type: protocore.SchemaTypeString, ZeroNotAllowed: true},
			"password_wo_version": {Type: protocore.SchemaTypeInt, ZeroNotAllowed: true},
			"authentication":      {Type: protocore.SchemaTypeString, Computed: true},
		},
	}
}

func idFields() []string {
	return []string{"project", "service_name", "username"}
}

func TestResetPassword(t *testing.T) {
	t.Parallel()

	const project, serviceName, username = "prj", "svc", "usr"
	ctx := context.Background()

	tests := []struct {
		name            string
		plan            map[string]any
		state           map[string]any
		config          map[string]any
		wantModifyCall  bool
		wantSetPassword *string
		wantErr         error
	}{
		{
			name: "C1: create without a password",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
			},
			state:           nil,
			config:          nil,
			wantModifyCall:  false,
			wantSetPassword: nil,
		},
		{
			name: "C2: create with password",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"password": "Custom$Pass1",
			},
			state:           nil,
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("Custom$Pass1"),
		},
		{
			name: "C3: create with password_wo",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"password_wo": "WriteOnlyPass$1", "password_wo_version": 1,
			},
			state:           nil,
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("WriteOnlyPass$1"),
		},
		{
			name: "C4: create with authentication",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"authentication": "mysql_native_password",
			},
			wantModifyCall:  true,
			wantSetPassword: nil, // The API generates a password
		},
		{
			name: "no change",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "SamePass",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "SamePass",
			},
			config:          nil,
			wantModifyCall:  false,
			wantSetPassword: nil,
			wantErr:         protocore.ErrNoChanges,
		},
		{
			name: "U1: change password",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "NewPass456",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("NewPass456"),
		},
		{
			name: "U1: password set in the service, the config has another",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "Configured",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
			},
			wantModifyCall:  true,
			wantSetPassword: new("Configured"),
		},
		{
			name: "U2: change password_wo_version",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo": "Rotated$2", "password_wo_version": 2,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("Rotated$2"),
		},
		{
			name: "U5, U6: remove password, or another field changes",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			config:          nil,
			wantModifyCall:  false,
			wantSetPassword: nil,
			wantErr:         protocore.ErrNoChanges,
		},
		{
			name: "U2: replace password with password_wo",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo": "WriteOnlyPass$1", "password_wo_version": 1,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("WriteOnlyPass$1"),
		},
		{
			name: "U1: replace password_wo with password",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "BackToCustom$99",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: new("BackToCustom$99"),
		},
		{
			name: "U3: remove password_wo",
			plan: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			config:          nil,
			wantModifyCall:  true,
			wantSetPassword: nil, // nil NewPassword: backend generates password
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			config := tt.config
			if config == nil {
				config = tt.plan
			}
			d, err := protocore.NewData(schemaInternal(), idFields(),
				protocore.WithPlan(tt.plan),
				protocore.WithState(tt.state),
				protocore.WithConfig(config, config),
			)
			require.NoError(t, err)

			if tt.wantModifyCall {
				authentication, _ := tt.plan["authentication"].(string)
				client.EXPECT().
					ServiceUserCredentialsModify(ctx, project, serviceName, username, &service.ServiceUserCredentialsModifyIn{
						Operation:      service.ServiceUserCredentialsModifyOperationTypeResetCredentials,
						Authentication: service.AuthenticationType(authentication),
						NewPassword:    tt.wantSetPassword,
					}).
					Return(&service.ServiceUserCredentialsModifyOut{}, nil)
			}

			err = serviceuser.ResetPassword(ctx, client, d)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

// A retried create gets "already exists": the user was made, so the password is still set.
func TestCreateAlreadyExists(t *testing.T) {
	t.Parallel()

	const project, serviceName, username = "prj", "svc", "usr"
	ctx := context.Background()
	plan := map[string]any{"project": project, "service_name": serviceName, "username": username, "password": "Secret$1"}
	d, err := protocore.NewData(schemaInternal(), idFields(), protocore.WithPlan(plan), protocore.WithConfig(plan, plan))
	require.NoError(t, err)

	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceUserCreate(ctx, project, serviceName, mock.Anything).
		Return(nil, avngen.Error{Status: http.StatusConflict, Message: "Service user already exists"})
	client.EXPECT().
		ServiceUserCredentialsModify(ctx, project, serviceName, username, &service.ServiceUserCredentialsModifyIn{
			Operation:   service.ServiceUserCredentialsModifyOperationTypeResetCredentials,
			NewPassword: new("Secret$1"),
		}).
		Return(&service.ServiceUserCredentialsModifyOut{}, nil)

	require.NoError(t, serviceuser.Create(ctx, client, d))
}

// The ID saves the user to the state, see protocore.Checkpoint. A user someone else made must stay out of it.
func TestCreateResetFails(t *testing.T) {
	t.Parallel()

	const project, serviceName, username = "prj", "svc", "usr"
	ctx := context.Background()
	plan := map[string]any{"project": project, "service_name": serviceName, "username": username, "password": "Secret$1"}
	newData := func() protocore.ResourceData {
		d, err := protocore.NewData(schemaInternal(), idFields(), protocore.WithPlan(plan), protocore.WithConfig(plan, plan))
		require.NoError(t, err)
		return d
	}

	t.Run("reset fails", func(t *testing.T) {
		resetErr := avngen.Error{Status: http.StatusBadRequest, Message: "Invalid password"}
		client := avngen.NewMockClient(t)
		client.EXPECT().ServiceUserCreate(ctx, project, serviceName, mock.Anything).Return(&service.ServiceUserCreateOut{}, nil)
		client.EXPECT().ServiceUserCredentialsModify(ctx, project, serviceName, username, mock.Anything).Return(nil, resetErr)

		d := newData()
		require.ErrorIs(t, serviceuser.Create(ctx, client, d), resetErr)
		require.Equal(t, "prj/svc/usr", d.ID())
	})

	t.Run("user already exists, reset fails", func(t *testing.T) {
		resetErr := avngen.Error{Status: http.StatusBadRequest, Message: "Invalid password"}
		client := avngen.NewMockClient(t)
		client.EXPECT().
			ServiceUserCreate(ctx, project, serviceName, mock.Anything).
			Return(nil, avngen.Error{Status: http.StatusConflict, Message: "Service user already exists"})
		client.EXPECT().ServiceUserCredentialsModify(ctx, project, serviceName, username, mock.Anything).Return(nil, resetErr)

		d := newData()
		require.ErrorIs(t, serviceuser.Create(ctx, client, d), resetErr)
		require.Empty(t, d.ID())
	})

	t.Run("create fails", func(t *testing.T) {
		createErr := avngen.Error{Status: http.StatusBadRequest, Message: "Invalid username"}
		client := avngen.NewMockClient(t)
		client.EXPECT().ServiceUserCreate(ctx, project, serviceName, mock.Anything).Return(nil, createErr)

		d := newData()
		require.ErrorIs(t, serviceuser.Create(ctx, client, d), createErr)
		require.Empty(t, d.ID())
	})
}

func TestUpdate(t *testing.T) {
	t.Parallel()

	const project, serviceName, username = "prj", "svc", "usr"
	ctx := context.Background()
	schema := func() *protocore.Schema {
		s := schemaInternal()
		s.Properties["pg_allow_replication"] = &protocore.Schema{Type: protocore.SchemaTypeBool, HoistedFrom: serviceuser.AccessControlField}
		return s
	}
	state := func() map[string]any {
		return map[string]any{
			"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
			"password": "OldPass", "authentication": "caching_sha2_password", "pg_allow_replication": false,
		}
	}
	setAccessControl := &service.ServiceUserCredentialsModifyIn{
		Operation:     service.ServiceUserCredentialsModifyOperationTypeSetAccessControl,
		AccessControl: &service.AccessControlIn{PGAllowReplication: new(true)},
	}
	resetCredentials := func(authentication service.AuthenticationType, password *string) *service.ServiceUserCredentialsModifyIn {
		return &service.ServiceUserCredentialsModifyIn{
			Operation:      service.ServiceUserCredentialsModifyOperationTypeResetCredentials,
			Authentication: authentication,
			NewPassword:    password,
		}
	}

	tests := []struct {
		name    string
		plan    map[string]any
		state   map[string]any
		want    []*service.ServiceUserCredentialsModifyIn
		wantErr error
	}{
		{
			name:    "no changes",
			wantErr: protocore.ErrNoChanges,
		},
		{
			name: "U6: access control change sends only the access control",
			plan: map[string]any{"pg_allow_replication": true},
			want: []*service.ServiceUserCredentialsModifyIn{setAccessControl},
		},
		{
			// Terraform plans it unknown when another field changes.
			name: "U6: access control change keeps the generated password",
			plan: map[string]any{"pg_allow_replication": true, "password": nil},
			want: []*service.ServiceUserCredentialsModifyIn{setAccessControl},
		},
		{
			name: "access control and password change",
			plan: map[string]any{"pg_allow_replication": true, "password": "NewPass456"},
			want: []*service.ServiceUserCredentialsModifyIn{setAccessControl, resetCredentials("caching_sha2_password", new("NewPass456"))},
		},
		{
			name: "password change",
			plan: map[string]any{"password": "NewPass456"},
			want: []*service.ServiceUserCredentialsModifyIn{resetCredentials("caching_sha2_password", new("NewPass456"))},
		},
		{
			name: "U4: authentication change sends the state password",
			plan: map[string]any{"authentication": "mysql_native_password", "password": nil},
			want: []*service.ServiceUserCredentialsModifyIn{resetCredentials("mysql_native_password", new("OldPass"))},
		},
		{
			name:  "U4: authentication change sends password_wo",
			plan:  map[string]any{"authentication": "mysql_native_password", "password": nil, "password_wo": "WriteOnlyPass$1", "password_wo_version": 1},
			state: map[string]any{"password": nil, "password_wo_version": 1},
			want:  []*service.ServiceUserCredentialsModifyIn{resetCredentials("mysql_native_password", new("WriteOnlyPass$1"))},
		},
		{
			name:  "U4: authentication change without a state password generates one",
			plan:  map[string]any{"authentication": "mysql_native_password", "password": nil},
			state: map[string]any{"password": nil},
			want:  []*service.ServiceUserCredentialsModifyIn{resetCredentials("mysql_native_password", nil)},
		},
		{
			name:  "U4: authentication change doesn't send a redacted password",
			plan:  map[string]any{"authentication": "mysql_native_password", "password": nil},
			state: map[string]any{"password": protocore.Redacted},
			want:  []*service.ServiceUserCredentialsModifyIn{resetCredentials("mysql_native_password", nil)},
		},
		{
			// With `ignore_changes = [password]`, Terraform copies the password from the state to the plan
			name:  "U4: authentication change doesn't send a planned redacted password",
			plan:  map[string]any{"authentication": "mysql_native_password", "password": protocore.Redacted},
			state: map[string]any{"password": protocore.Redacted},
			want:  []*service.ServiceUserCredentialsModifyIn{resetCredentials("mysql_native_password", nil)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			isNil := func(_ string, v any) bool { return v == nil }
			current, plan := state(), state()
			maps.Copy(current, tt.state)
			maps.DeleteFunc(current, isNil)
			maps.Copy(plan, tt.plan)
			maps.DeleteFunc(plan, isNil)
			d, err := protocore.NewData(schema(), idFields(),
				protocore.WithPlan(plan),
				protocore.WithState(current),
				protocore.WithConfig(plan, plan),
			)
			require.NoError(t, err)

			client := avngen.NewMockClient(t)
			var prev *mock.Call
			for _, req := range tt.want {
				call := client.EXPECT().
					ServiceUserCredentialsModify(ctx, project, serviceName, username, req).
					Return(&service.ServiceUserCredentialsModifyOut{}, nil).
					Once()
				if prev != nil {
					call.NotBefore(prev)
				}
				prev = call
			}

			require.ErrorIs(t, serviceuser.Update(ctx, client, d), tt.wantErr)
		})
	}
}

// TestPasswordRead proves what README.md says each read stores, and whether it repeats.
func TestPasswordRead(t *testing.T) {
	t.Parallel()

	const generated = "Generated"
	user := func(fields map[string]any) map[string]any {
		m := map[string]any{"id": "prj/svc/usr", "project": "prj", "service_name": "svc", "username": "usr"}
		maps.Copy(m, fields)
		return m
	}

	tests := []struct {
		name    string
		plan    map[string]any // Nil for a refresh
		state   map[string]any // Nil for a create
		api     any
		want    any
		repeats bool // The read repeats, and the next one returns the generated password
	}{
		{name: "C3: create with password_wo", plan: user(map[string]any{"password_wo_version": 1}), api: generated},
		{name: "R1: refresh with password_wo", state: user(map[string]any{"password_wo_version": 1}), api: generated},
		{
			name:  "U2: password replaced with password_wo",
			plan:  user(map[string]any{"password_wo_version": 1}),
			state: user(map[string]any{"password": "Old"}),
			api:   "Old",
		},
		{name: "C2: create with password", plan: user(map[string]any{"password": "New"}), api: generated, want: "New"},
		{name: "C2: create with password, null", plan: user(map[string]any{"password": "New"}), repeats: true, want: "New"},
		{
			name:  "U1: password changed",
			plan:  user(map[string]any{"password": "New"}),
			state: user(map[string]any{"password": "Old"}),
			api:   "New",
			want:  "New",
		},
		{
			name:    "U1: password changed, null",
			plan:    user(map[string]any{"password": "New"}),
			state:   user(map[string]any{"password": "Old"}),
			repeats: true,
			want:    "New",
		},
		{name: "R3: refresh, redacted", state: user(map[string]any{"password": "Old"}), api: protocore.Redacted, want: "Old"},
		{
			name:  "U5, U6: password removed or another field changed, redacted",
			plan:  user(nil),
			state: user(map[string]any{"password": "Old"}),
			api:   protocore.Redacted,
			want:  "Old",
		},
		{name: "R3: refresh, redacted, null in the state", state: user(nil), api: protocore.Redacted, want: protocore.Redacted},
		{
			name:  "U3: password_wo removed, redacted",
			plan:  user(nil),
			state: user(map[string]any{"password_wo_version": 1}),
			api:   protocore.Redacted,
			want:  protocore.Redacted,
		},
		{name: "C1: create, redacted", plan: user(nil), api: protocore.Redacted, want: protocore.Redacted},
		{name: "R2: refresh", state: user(map[string]any{"password": "Old"}), api: "Reset", want: "Reset"},
		{name: "C1: create", plan: user(nil), api: generated, want: generated},
		{
			name:  "U5, U6: password removed or another field changed",
			plan:  user(nil),
			state: user(map[string]any{"password": "Old"}),
			api:   "Reset",
			want:  "Reset",
		},
		{name: "C1: create, null", plan: user(nil), repeats: true, want: generated},
		{name: "C4: create with authentication, null", plan: user(map[string]any{"authentication": "mysql_native_password"}), repeats: true, want: generated},
		{
			name:    "U3: password_wo removed, null",
			plan:    user(nil),
			state:   user(map[string]any{"password_wo_version": 1}),
			repeats: true,
			want:    generated,
		},
		{
			name:    "U4: authentication changed, null",
			plan:    user(map[string]any{"authentication": "mysql_native_password"}),
			state:   user(map[string]any{"authentication": "caching_sha2_password"}),
			repeats: true,
			want:    generated,
		},
		{name: "U5, U6: password removed or another field changed, null", plan: user(nil), state: user(map[string]any{"password": "Old"})},
		{name: "U6: another field changed, null in the state too", plan: user(nil), state: user(nil)},
		{
			name:  "U6: another field changed, password configured",
			plan:  user(map[string]any{"password": "Same"}),
			state: user(map[string]any{"password": "Same"}),
			want:  "Same",
		},
		{name: "R4: refresh, null", state: user(map[string]any{"password": "Old"})},
		{name: "R4: refresh, null in the state too", state: user(nil)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// The API and the client can return null, "" or omit it
			responses := []map[string]any{{"password": tt.api}}
			if tt.api == nil {
				responses = append(responses, map[string]any{"password": ""}, map[string]any{})
			}
			for _, rsp := range responses {
				var opts []protocore.DataOpt
				if tt.plan != nil {
					opts = append(opts, protocore.WithPlan(tt.plan), protocore.WithConfig(tt.plan, tt.plan))
				}
				if tt.state != nil {
					opts = append(opts, protocore.WithState(tt.state))
				}
				d, err := protocore.NewData(schemaInternal(), idFields(), opts...)
				require.NoError(t, err)

				err = d.Flatten(rsp, serviceuser.PasswordFlatten)
				if tt.repeats {
					require.ErrorIs(t, err, protocore.ErrRefreshStateDesired, "%v", rsp)
					err = d.Flatten(map[string]any{"password": generated}, serviceuser.PasswordFlatten)
				}
				require.NoError(t, err, "%v", rsp)
				require.Equal(t, tt.want, d.Result()["password"], "%v", rsp)
			}
		})
	}
}
