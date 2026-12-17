package byocpermissions

import (
	"errors"
	"maps"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/byoc"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestPermissionsAfterWrite(t *testing.T) {
	t.Parallel()

	const org, env = "org1234567890", "00000000-0000-4000-8000-000000000001"
	plan := map[string]any{
		"organization_id": org, "custom_cloud_environment_id": env,
		"accounts": []any{}, "projects": []any{"trial"},
	}
	grants := &byoc.CustomCloudEnvironmentPermissionsSetIn{Accounts: []string{}, Projects: []string{"trial"}}

	t.Run("a failed confirmation warns and keeps the grants managed", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		hub := protocore.New(client, nil)
		api := client.EXPECT()
		api.CustomCloudEnvironmentPermissionsSet(mock.Anything, org, env, grants).Return(nil).Once()
		unavailable := errors.New("read unavailable")
		api.CustomCloudEnvironmentPermissionsGet(mock.Anything, org, env).Return(nil, unavailable).Twice()

		d, err := Resource.NewData(protocore.WithConfig(plan, plan), protocore.WithPlan(plan))
		require.NoError(t, err)
		var warnings []protocore.Warning
		ctx := protocore.WithWarnings(t.Context(), func(w protocore.Warning) { warnings = append(warnings, w) })
		require.NoError(t, hub.Create(ctx, Resource, d, nil))
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0].Detail, "terraform plan")
		require.Equal(t, org+"/"+env, d.ID())
		require.Equal(t, []any{"trial"}, d.Get("projects"))

		state, err := Resource.NewData(protocore.WithState(d.Result()))
		require.NoError(t, err)
		_, err = hub.Read(t.Context(), Resource, state)
		require.ErrorIs(t, err, unavailable)
		api.CustomCloudEnvironmentPermissionsSet(mock.Anything, org, env,
			&byoc.CustomCloudEnvironmentPermissionsSetIn{Accounts: []string{}, Projects: []string{}}).Return(nil).Once()
		require.NoError(t, hub.Delete(t.Context(), Resource, state))
	})

	t.Run("a failed write leaves no managed grants", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		hub := protocore.New(client, nil)
		denied := errors.New("write denied")
		client.EXPECT().CustomCloudEnvironmentPermissionsSet(mock.Anything, org, env, grants).Return(denied).Once()
		d, err := Resource.NewData(protocore.WithConfig(plan, plan), protocore.WithPlan(plan))
		require.NoError(t, err)
		err = hub.Create(t.Context(), Resource, d, func() { t.Fatal("unexpected checkpoint") })
		require.ErrorIs(t, err, denied)
		require.Empty(t, d.ID())
	})

	t.Run("a mismatch warns without replacing the requested grants", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().CustomCloudEnvironmentPermissionsSet(mock.Anything, org, env, grants).Return(nil).Once()
		client.EXPECT().CustomCloudEnvironmentPermissionsGet(mock.Anything, org, env).
			Return(&byoc.CustomCloudEnvironmentPermissionsGetOut{Accounts: []string{}, Projects: []string{}}, nil).Once()
		d, err := Resource.NewData(protocore.WithConfig(plan, plan), protocore.WithPlan(plan))
		require.NoError(t, err)
		var warnings []protocore.Warning
		ctx := protocore.WithWarnings(t.Context(), func(w protocore.Warning) { warnings = append(warnings, w) })
		require.NoError(t, protocore.New(client, nil).Create(ctx, Resource, d, nil))
		require.Len(t, warnings, 1)
		require.Contains(t, warnings[0].Summary, "differ")
		require.Equal(t, org+"/"+env, d.ID())
		require.Equal(t, []any{"trial"}, d.Get("projects"))
	})

	t.Run("an update keeps the identity and new lists", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().CustomCloudEnvironmentPermissionsSet(mock.Anything, org, env, grants).Return(nil).Once()
		client.EXPECT().CustomCloudEnvironmentPermissionsGet(mock.Anything, org, env).
			Return(&byoc.CustomCloudEnvironmentPermissionsGetOut{Accounts: []string{}, Projects: []string{"trial"}}, nil).Once()
		prior := map[string]any{
			"id": org + "/" + env, "organization_id": org, "custom_cloud_environment_id": env,
			"accounts": []any{"team"}, "projects": []any{},
		}
		next := maps.Clone(plan)
		next["id"] = prior["id"]
		d, err := Resource.NewData(protocore.WithConfig(plan, plan), protocore.WithPlan(next), protocore.WithState(prior))
		require.NoError(t, err)
		ctx := protocore.WithWarnings(t.Context(), func(w protocore.Warning) { t.Errorf("unexpected warning: %v", w) })
		changed, err := protocore.New(client, nil).Update(ctx, Resource, d, nil)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, next, d.Result())
	})
}
