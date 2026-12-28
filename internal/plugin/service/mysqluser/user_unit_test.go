package mysqluser

import (
	"context"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
)

func TestResetPassword(t *testing.T) {
	t.Parallel()

	const project, serviceName, username = "prj", "svc", "usr"
	ctx := context.Background()

	tests := []struct {
		name               string
		plan               map[string]any
		state              map[string]any
		config             map[string]any
		wantModifyCall     bool
		wantAuthentication string
		wantSetPassword    *string
		wantErr            error
	}{
		{
			name: "new resource without password and authentication does not call Modify",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
			},
			state:              nil,
			wantModifyCall:     false,
			wantAuthentication: "",
			wantSetPassword:    nil,
		},
		{
			name: "new resource with authentication but no password calls Modify with nil password",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"authentication": "caching_sha2_password",
			},
			state:              nil,
			wantModifyCall:     true,
			wantAuthentication: "caching_sha2_password",
			wantSetPassword:    nil,
		},
		{
			name: "new resource with password calls Modify",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"password": "Custom$Pass1",
			},
			state:              nil,
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("Custom$Pass1"),
		},
		{
			name: "new resource with password and authentication calls Modify",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"password": "Custom$Pass1", "authentication": "mysql_native_password",
			},
			state:              nil,
			wantModifyCall:     true,
			wantAuthentication: "mysql_native_password",
			wantSetPassword:    new("Custom$Pass1"),
		},
		{
			name: "new resource with password_wo calls Modify",
			plan: map[string]any{
				"project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			state: nil,
			config: map[string]any{
				"password_wo": "WriteOnlyPass$1",
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("WriteOnlyPass$1"),
		},
		{
			name: "existing resource no password or authentication change does not call Modify",
			plan: map[string]any{
				"password": "SamePass",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "SamePass",
			},
			wantModifyCall:     false,
			wantAuthentication: "",
			wantSetPassword:    nil,
			wantErr:            adapter.ErrNoChanges,
		},
		{
			name: "existing resource password changed calls Modify",
			plan: map[string]any{
				"password": "NewPass456",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("NewPass456"),
		},
		{
			name: "existing resource authentication changed calls Modify",
			plan: map[string]any{
				"password": "SamePass", "authentication": "mysql_native_password",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "SamePass", "authentication": "caching_sha2_password",
			},
			wantModifyCall:     true,
			wantAuthentication: "mysql_native_password",
			wantSetPassword:    new("SamePass"),
		},
		{
			name: "existing resource password_wo_version changed calls Modify",
			plan: map[string]any{
				"password_wo_version": 2,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			config: map[string]any{
				"password_wo": "Rotated$2",
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("Rotated$2"),
		},
		{
			name: "existing resource password omitted does not call Modify",
			plan: make(map[string]any),
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			wantModifyCall:     false, // the plan of a generated password looks the same: the user keeps it
			wantAuthentication: "",
			wantSetPassword:    nil,
			wantErr:            adapter.ErrNoChanges,
		},
		{
			name: "existing resource switch from password to password_wo calls Modify",
			plan: map[string]any{
				"password_wo_version": 1,
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password": "OldPass",
			},
			config: map[string]any{
				"password_wo": "WriteOnlyPass$1",
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("WriteOnlyPass$1"),
		},
		{
			name: "existing resource switch from password_wo back to password calls Modify",
			plan: map[string]any{
				"password": "BackToCustom$99",
			},
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    new("BackToCustom$99"),
		},
		{
			name: "existing resource password_wo removed calls Modify with nil so backend generates",
			state: map[string]any{
				"id": "prj/svc/usr", "project": project, "service_name": serviceName, "username": username,
				"password_wo_version": 1,
			},
			wantModifyCall:     true,
			wantAuthentication: "",
			wantSetPassword:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			d, err := adapter.NewResourceData(resourceSchemaInternal(), ResourceOptions.IdentityFields,
				adapter.WithTestPlan(tt.plan),
				adapter.WithTestState(tt.state),
				adapter.WithTestConfig(tt.config),
			)
			require.NoError(t, err)

			if tt.wantModifyCall {
				client.EXPECT().
					ServiceUserCredentialsModify(ctx, project, serviceName, username, &service.ServiceUserCredentialsModifyIn{
						Operation:      service.ServiceUserCredentialsModifyOperationTypeResetCredentials,
						Authentication: service.AuthenticationType(tt.wantAuthentication),
						NewPassword:    tt.wantSetPassword,
					}).
					Return(&service.ServiceUserCredentialsModifyOut{}, nil)
			}

			view := resetPassword
			if tt.state != nil {
				view = ResourceOptions.Update
			}
			require.ErrorIs(t, view(ctx, client, d), tt.wantErr)
		})
	}
}

// Changing the authentication resets the password too: a blank read must not bring the old one back.
func TestAuthenticationChangeWaitsForGeneratedPassword(t *testing.T) {
	t.Parallel()

	user := func(kv map[string]any) map[string]any {
		m := map[string]any{"id": "prj/svc/usr", "project": "prj", "service_name": "svc", "username": "usr"}
		for k, v := range kv {
			m[k] = v
		}
		return m
	}
	plan := user(map[string]any{"authentication": "caching_sha2_password"})
	d, err := adapter.NewResourceData(resourceSchemaInternal(), ResourceOptions.IdentityFields,
		adapter.WithTestPlan(plan),
		adapter.WithTestState(user(map[string]any{"authentication": "mysql_native_password", "password": "OldPass"})),
		adapter.WithTestConfig(plan),
	)
	require.NoError(t, err)

	read := func(password string) error {
		rsp := map[string]any{"username": "usr", "authentication": "caching_sha2_password", "password": password}
		require.NoError(t, d.Flatten(rsp, flattenModifier(t.Context(), avngen.NewMockClient(t))))
		return ResourceOptions.RefreshState.Check(d)
	}
	require.ErrorContains(t, read(""), "password is not available yet")
	require.NoError(t, read("Generated"))
	require.Equal(t, "Generated", d.Get("password"))
}
