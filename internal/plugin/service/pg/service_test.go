package pg

import (
	"context"
	"maps"
	"testing"
	"testing/synctest"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
)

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
				d, err := terraform.NewResourceData(resourceSchemaInternal(), ResourceOptions.IdentityFields,
					terraform.WithTestState(map[string]any{
						"id": project + "/" + name, "project": project, "service_name": name,
						"pg_user_config": []any{map[string]any{"pg_version": tc.server}},
					}),
					terraform.WithTestConfig(map[string]any{"pg_user_config": []any{tc.configured}}),
					terraform.WithTestPlan(map[string]any{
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
				update := withUpgradeCheck(func(context.Context, avngen.Client, terraform.ResourceData) error {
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
