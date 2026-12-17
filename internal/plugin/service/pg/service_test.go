package pg

import (
	"cmp"
	"context"
	"maps"
	"testing"
	"testing/synctest"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// Updating either setting can reset the other one. SDKv2 can leave its old
// value in state even when the configuration omits it.
func TestPlanSynchronousCommit(t *testing.T) {
	t.Parallel()

	const commitKey = "synchronous_commit"
	const replicationKey = "synchronous_replication"
	for _, tc := range []struct {
		name            string
		replication     string
		commit          string
		wantReplication any
		wantCommit      any
	}{
		{name: "change replication", replication: "quorum", wantReplication: "quorum", wantCommit: protocore.Unknown},
		{name: "change commit", commit: "remote_write", wantReplication: protocore.Unknown, wantCommit: "remote_write"},
		{name: "unchanged replication", replication: "off", wantReplication: "off", wantCommit: "off"},
		{name: "unchanged commit", commit: "off", wantReplication: "off", wantCommit: "off"},
		{name: "unrelated change", wantReplication: "off", wantCommit: "off"},
		{name: "both configured", replication: "off", commit: "local", wantReplication: "off", wantCommit: "local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := func(replication, value string, connections int64) map[string]any {
				pg := map[string]any{"max_connections": connections}
				if value != "" {
					pg[commitKey] = value
				}
				root := map[string]any{"pg": []any{pg}}
				if replication != "" {
					root[replicationKey] = replication
				}
				return map[string]any{
					"project": "p", "service_name": "db",
					"pg_user_config": []any{root},
				}
			}
			state := config("off", "off", 150)
			state["id"] = "p/db"
			cfg := config(tc.replication, tc.commit, 151)
			plan := config(cmp.Or(tc.replication, "off"), cmp.Or(tc.commit, "off"), 151)
			d, err := Resource.NewData(protocore.WithConfig(cfg, cfg), protocore.WithState(state),
				protocore.WithPlan(plan), protocore.WithPreservePlanValues())
			require.NoError(t, err)
			client := avngen.NewMockClient(t)
			client.EXPECT().StaticIPList(t.Context(), "p").Return(nil, nil)
			require.NoError(t, Resource.ModifyPlan(t.Context(), client, d))
			root := protocore.FirstObject(d.Result()["pg_user_config"])
			pg := protocore.FirstObject(root["pg"])
			require.Equal(t, tc.wantReplication, root[replicationKey])
			require.Equal(t, tc.wantCommit, pg[commitKey])
			require.EqualValues(t, 151, pg["max_connections"])
		})
	}
}

// SDKv2 stored the bootstrap integration even if it wasn't configured. Removing
// it from state must not send an update that powers on a stopped replica.
func TestOmitBootstrapIntegration(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"read_replica", "disaster_recovery"} {
		t.Run(kind, func(t *testing.T) {
			original := map[string]any{
				"id": "project/replica", "project": "project", "service_name": "replica",
				"service_integrations": []any{map[string]any{
					"integration_type": kind, "source_service_name": "parent",
				}},
			}
			plan := maps.Clone(original)
			plan["service_integrations"] = []any{}
			d, err := Resource.NewData(protocore.WithPlan(plan), protocore.WithState(original))
			require.NoError(t, err)
			require.ErrorIs(t, d.Expand(new(service.ServiceUpdateIn)), protocore.ErrNoChanges)

			plan["termination_protection"] = true
			d, err = Resource.NewData(protocore.WithPlan(plan), protocore.WithState(original))
			require.NoError(t, err)
			req := new(map[string]any)
			require.NoError(t, d.Expand(req))
			require.Equal(t, true, (*req)["termination_protection"])
			require.NotContains(t, *req, "service_integrations")

			create := maps.Clone(original)
			delete(create, "id")
			d, err = Resource.NewData(protocore.WithPlan(create))
			require.NoError(t, err)
			require.NoError(t, d.Expand(req))
			require.Contains(t, *req, "service_integrations")
		})
	}
}

func TestWithUpgradeCheck(t *testing.T) {
	const project, name = "project", "pg-test"
	for _, tc := range []struct {
		name       string
		configured map[string]any
		server     string
		checkTask  bool
		refused    bool
	}{
		{name: "upgrade passes", configured: map[string]any{"pg_version": "17"}, server: "16", checkTask: true},
		{name: "upgrade fails", configured: map[string]any{"pg_version": "17"}, server: "16", checkTask: true, refused: true},
		{name: "same version", configured: map[string]any{"pg_version": "17"}, server: "17"},
		{name: "ignored version", configured: map[string]any{"pg_version": "16"}, server: "17"},
		{name: "upgrade to the planned target", configured: map[string]any{"pg_version": "18"}, server: "16", checkTask: true},
		{name: "version omitted", configured: map[string]any{"backup_hour": 2}, server: "16"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				planned := maps.Clone(tc.configured)
				planned["pg_version"] = "17"
				config := map[string]any{"pg_user_config": []any{tc.configured}}
				d, err := protocore.NewData(resourceSchemaInternal(), Resource.IdentityFields,
					protocore.WithState(map[string]any{
						"id": project + "/" + name, "project": project, "service_name": name,
						"pg_user_config": []any{map[string]any{"pg_version": tc.server}},
					}),
					protocore.WithConfig(config, config),
					protocore.WithPlan(map[string]any{
						"project": project, "service_name": name,
						"pg_user_config": []any{planned},
					}),
				)
				require.NoError(t, err)

				client := avngen.NewMockClient(t)
				client.EXPECT().ServiceGet(ctx, project, name).Return(&service.ServiceGetOut{UserConfig: map[string]any{"pg_version": tc.server}}, nil).Maybe()
				finished := false
				if tc.checkTask {
					client.EXPECT().ServiceTaskCreate(ctx, project, name, &service.ServiceTaskCreateIn{
						TargetVersion: new("17"), TaskType: service.TaskTypeUpgradeCheck,
					}).Return(&service.ServiceTaskCreateOut{TaskId: "task-id"}, nil).Once()
					poll := client.EXPECT().ServiceTaskGet(ctx, project, name, "task-id")
					poll.Return(&service.ServiceTaskGetOut{}, nil).Once()
					client.EXPECT().ServiceTaskGet(ctx, project, name, "task-id").RunAndReturn(func(context.Context, string, string, string) (*service.ServiceTaskGetOut, error) {
						finished = true
						if tc.refused {
							return &service.ServiceTaskGetOut{Result: "incompatible extension"}, nil
						}
						return &service.ServiceTaskGetOut{Success: true, Result: "passed"}, nil
					})
				}

				updated := false
				update := withUpgradeCheck(func(context.Context, avngen.Client, protocore.ResourceData) error {
					require.Equal(t, tc.checkTask, finished, "an upgrade must finish its check before updating the service")
					updated = true
					return nil
				})
				err = update(ctx, client, d)
				if tc.refused {
					require.ErrorContains(t, err, "incompatible extension")
					require.False(t, updated)
					return
				}
				require.NoError(t, err)
				require.True(t, updated)
			})
		})
	}
}
