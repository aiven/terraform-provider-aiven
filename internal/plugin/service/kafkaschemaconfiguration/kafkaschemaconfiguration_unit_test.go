package kafkaschemaconfiguration

import (
	"context"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestCreateView_withLevel(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-create-level"
		serviceName = "test-service-ksc-create-level"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).
		Once()
	mockClient.EXPECT().
		ServiceSchemaRegistryGlobalConfigPut(
			ctx,
			project,
			serviceName,
			&kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn{
				Compatibility: kafkaschemaregistry.CompatibilityTypeForward,
			},
		).
		Return(kafkaschemaregistry.CompatibilityTypeForward, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithPlan(map[string]any{
			"project":             project,
			"service_name":        serviceName,
			"compatibility_level": "FORWARD",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, createView(ctx, mockClient, d))
	require.Equal(t, project+"/"+serviceName, d.ID())
}

func TestCreateView_withoutLevel(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-create-empty"
		serviceName = "test-service-ksc-create-empty"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithPlan(map[string]any{
			"project":      project,
			"service_name": serviceName,
		}),
	)
	require.NoError(t, err)
	require.NoError(t, createView(ctx, mockClient, d))
	require.Equal(t, project+"/"+serviceName, d.ID())
}

func TestCreateView_schemaRegistryDisabled(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-create-disabled"
		serviceName = "test-service-ksc-create-disabled"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": false}}, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithPlan(map[string]any{
			"project":      project,
			"service_name": serviceName,
		}),
	)
	require.NoError(t, err)
	require.ErrorIs(t, createView(ctx, mockClient, d), errRegistryDisabled)
}

func TestUpdateViewTimeoutOnly(t *testing.T) {
	t.Parallel()

	const project, kafka = "project", "kafka"
	for _, tc := range []struct {
		name   string
		config map[string]any
	}{
		{"configured level", map[string]any{"compatibility_level": "BACKWARD"}},
		{"level retained from state", map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			values := func(timeout string) map[string]any {
				return map[string]any{
					"project":             project,
					"service_name":        kafka,
					"compatibility_level": "BACKWARD",
					"timeouts":            map[string]any{"update": timeout},
				}
			}
			d, err := Resource.NewData(
				protocore.WithConfig(tc.config, tc.config),
				protocore.WithState(values("1m")),
				protocore.WithPlan(values("2m")),
			)
			require.NoError(t, err)
			// A saved plan must not overwrite a newer registry policy on a timeout change.
			client := avngen.NewMockClient(t)
			require.ErrorIs(t, updateView(t.Context(), client, d), protocore.ErrNoChanges)
		})
	}
}

func TestReadView_schemaRegistryDisabled(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-read-disabled"
		serviceName = "test-service-ksc-read-disabled"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": false}}, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithState(map[string]any{
			"id":           project + "/" + serviceName,
			"project":      project,
			"service_name": serviceName,
		}),
	)
	require.NoError(t, err)
	err = readView(ctx, mockClient, d)
	require.Error(t, err)
	require.True(t, protocore.IsNotFound(err))
}

func TestDeleteView_resetsBackward(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-delete"
		serviceName = "test-service-ksc-delete"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": true}}, nil).
		Once()
	mockClient.EXPECT().
		ServiceSchemaRegistryGlobalConfigPut(
			ctx,
			project,
			serviceName,
			&kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn{
				Compatibility: kafkaschemaregistry.CompatibilityTypeBackward,
			},
		).
		Return(kafkaschemaregistry.CompatibilityTypeBackward, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithState(map[string]any{
			"id":                  project + "/" + serviceName,
			"project":             project,
			"service_name":        serviceName,
			"compatibility_level": "FORWARD",
		}),
	)
	require.NoError(t, err)
	require.NoError(t, deleteView(ctx, mockClient, d))
}

func TestDeleteView_schemaRegistryDisabled(t *testing.T) {
	t.Parallel()

	const (
		project     = "test-project-ksc-delete-disabled"
		serviceName = "test-service-ksc-delete-disabled"
	)
	ctx := context.Background()
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, project, serviceName).
		Return(&service.ServiceGetOut{UserConfig: map[string]any{"schema_registry": false}}, nil).
		Once()

	d, err := protocore.NewData(
		resourceSchemaInternal(),
		Resource.IdentityFields,
		protocore.WithState(map[string]any{
			"id":           project + "/" + serviceName,
			"project":      project,
			"service_name": serviceName,
		}),
	)
	require.NoError(t, err)
	require.NoError(t, deleteView(ctx, mockClient, d))
}
