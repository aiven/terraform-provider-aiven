package pguser

import (
	"context"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestCreateView(t *testing.T) {
	ctx := context.Background()
	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceUserCreate(mock.Anything, "my-project", "my-pg", &service.ServiceUserCreateIn{
			Username: "myuser",
			AccessControl: &service.AccessControlIn{
				PGAllowReplication: new(true),
			},
		}).
		Return(&service.ServiceUserCreateOut{}, nil).
		Once()
	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithPlan(map[string]any{
			"project":              "my-project",
			"service_name":         "my-pg",
			"username":             "myuser",
			"pg_allow_replication": true,
		}),
	)
	require.NoError(t, err)
	require.NoError(t, Resource.Create(ctx, client, d))
}

func TestUpdateView(t *testing.T) {
	values := func() map[string]any {
		return map[string]any{
			"id":                   "my-project/my-pg/myuser",
			"project":              "my-project",
			"service_name":         "my-pg",
			"username":             "myuser",
			"password":             "secret",
			"pg_allow_replication": false,
		}
	}
	newResourceData := func(t *testing.T, plan, state map[string]any) *protocore.Data {
		d, err := protocore.NewData(
			resourceSchemaInternal(),
			Resource.IdentityFields,
			protocore.WithPlan(plan),
			protocore.WithState(state),
		)
		require.NoError(t, err)
		return d
	}

	// The mock fails on any call
	t.Run("no changes", func(t *testing.T) {
		plan := values()
		plan["timeouts"] = map[string]any{"update": "20m"}
		d := newResourceData(t, plan, values())
		err := Resource.Update(context.Background(), avngen.NewMockClient(t), d)
		require.ErrorIs(t, err, protocore.ErrNoChanges)
	})

	t.Run("access control change", func(t *testing.T) {
		ctx := context.Background()
		client := avngen.NewMockClient(t)
		plan := values()
		plan["pg_allow_replication"] = true
		client.EXPECT().
			ServiceUserCredentialsModify(mock.Anything, "my-project", "my-pg", "myuser", &service.ServiceUserCredentialsModifyIn{
				Operation: service.ServiceUserCredentialsModifyOperationTypeSetAccessControl,
				AccessControl: &service.AccessControlIn{
					PGAllowReplication: new(true),
				},
			}).
			Return(&service.ServiceUserCredentialsModifyOut{}, nil).
			Once()
		d := newResourceData(t, plan, values())
		require.NoError(t, Resource.Update(ctx, client, d))
	})
}

func TestRefreshStateCheck(t *testing.T) {
	cases := []struct {
		name   string
		config map[string]any
		ignore bool
		read   map[string]any
		ok     bool
	}{
		{
			name:   "matches the config",
			config: map[string]any{"pg_allow_replication": false},
			read:   map[string]any{"password": "secret", "pg_allow_replication": false},
			ok:     true,
		},
		{
			name:   "previous value",
			config: map[string]any{"pg_allow_replication": false},
			read:   map[string]any{"password": "secret", "pg_allow_replication": true},
		},
		{
			name:   "ignore_changes keeps the planned value",
			config: map[string]any{"pg_allow_replication": false},
			ignore: true,
			read:   map[string]any{"password": "secret", "pg_allow_replication": true},
			ok:     true,
		},
		{
			name:   "not configured",
			config: map[string]any{},
			read:   map[string]any{"password": "secret", "pg_allow_replication": true},
			ok:     true,
		},
		{
			name:   "no password",
			config: map[string]any{"pg_allow_replication": true},
			read:   map[string]any{"pg_allow_replication": true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := map[string]any{"project": "p", "service_name": "pg", "username": "u"}
			if value, ok := tc.config["pg_allow_replication"]; ok {
				plan["pg_allow_replication"] = value
			}
			if tc.ignore {
				plan["pg_allow_replication"] = true
			}
			d, err := protocore.NewData(
				resourceSchemaInternal(),
				Resource.IdentityFields,
				protocore.WithConfig(tc.config, tc.config),
				protocore.WithPlan(plan),
			)
			require.NoError(t, err)
			err = d.Flatten(tc.read, flattenModifier(t.Context(), nil))
			if err == nil {
				err = Resource.RefreshStateCheck(d)
			}
			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, protocore.ErrRefreshStateDesired)
			}
		})
	}
}
