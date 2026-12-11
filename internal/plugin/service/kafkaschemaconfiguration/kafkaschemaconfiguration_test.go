package kafkaschemaconfiguration_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/mock"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const resourceName = "aiven_kafka_schema_configuration.foo"

func TestAccAivenKafkaSchemaConfiguration_retryFailedAdoption(t *testing.T) {
	acc.SkipIfNotAcc(t)
	const projectName, serviceName = "test-project", "kafka-adoption"
	client, providers := testAccKafkaSchemaConfigurationMockProvider(t, projectName, serviceName)
	api := client.EXPECT()
	api.ServiceSchemaRegistryGlobalConfigGet(mock.Anything, projectName, serviceName).RunAndReturn(
		func(ctx context.Context, _, _ string) (kafkaschemaregistry.CompatibilityType, error) {
			<-ctx.Done()
			return "", ctx.Err()
		}).Once()
	api.ServiceSchemaRegistryGlobalConfigGet(mock.Anything, projectName, serviceName).Return(kafkaschemaregistry.CompatibilityTypeFull, nil)
	// Only the final destroy should reset the existing policy.
	api.ServiceSchemaRegistryGlobalConfigPut(mock.Anything, projectName, serviceName, mock.Anything).Return(kafkaschemaregistry.CompatibilityTypeBackward, nil)

	config := testAccKafkaSchemaConfigurationConfig(projectName, serviceName, `timeouts { create = "1s" }`)
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providers,
		Steps: []resource.TestStep{
			{Config: config, ExpectError: regexp.MustCompile(`context deadline exceeded`)},
			{
				Config: config,
				Check: func(state *terraform.State) error {
					client.AssertNumberOfCalls(t, "ServiceSchemaRegistryGlobalConfigPut", 0)
					return resource.TestCheckResourceAttr(resourceName, "compatibility_level", "FULL")(state)
				},
			},
		},
	})
}

func TestAccAivenKafkaSchemaConfiguration_staleReadAfterWrite(t *testing.T) {
	acc.SkipIfNotAcc(t)
	const projectName, serviceName = "test-project", "kafka-lagging-replica"
	client, providers := testAccKafkaSchemaConfigurationMockProvider(t, projectName, serviceName)
	api := client.EXPECT()
	var mu sync.Mutex
	primary := kafkaschemaregistry.CompatibilityTypeBackward
	replica := primary
	api.ServiceSchemaRegistryGlobalConfigPut(mock.Anything, projectName, serviceName, mock.Anything).RunAndReturn(
		func(_ context.Context, _, _ string, in *kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn) (kafkaschemaregistry.CompatibilityType, error) {
			mu.Lock()
			defer mu.Unlock()
			primary = in.Compatibility
			return primary, nil
		})
	api.ServiceSchemaRegistryGlobalConfigGet(mock.Anything, projectName, serviceName).RunAndReturn(
		func(context.Context, string, string) (kafkaschemaregistry.CompatibilityType, error) {
			mu.Lock()
			defer mu.Unlock()
			visible := replica
			replica = primary
			return visible, nil
		})

	writeStep := func(action plancheck.ResourceActionType, level kafkaschemaregistry.CompatibilityType, writes int) resource.TestStep {
		return resource.TestStep{
			Config: testAccKafkaSchemaConfigurationConfig(projectName, serviceName, fmt.Sprintf("compatibility_level = %q", level)),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, action)},
			},
			Check: func(state *terraform.State) error {
				mu.Lock()
				defer mu.Unlock()
				// The replica catches up before Terraform's next independent refresh.
				replica = primary
				if primary != level {
					return fmt.Errorf("expected registry level %q, got %q", level, primary)
				}
				client.AssertNumberOfCalls(t, "ServiceSchemaRegistryGlobalConfigPut", writes)
				return resource.TestCheckResourceAttr(resourceName, "compatibility_level", string(level))(state)
			},
		}
	}
	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: providers,
		Steps: []resource.TestStep{
			writeStep(plancheck.ResourceActionCreate, kafkaschemaregistry.CompatibilityTypeFull, 1),
			writeStep(plancheck.ResourceActionUpdate, kafkaschemaregistry.CompatibilityTypeForward, 2),
		},
	})
}

func testAccKafkaSchemaConfigurationMockProvider(t *testing.T, projectName, serviceName string) (*avngen.MockClient, map[string]func() (tfprotov6.ProviderServer, error)) {
	t.Helper()
	client := avngen.NewMockClient(t)
	client.EXPECT().ServiceGet(mock.Anything, projectName, serviceName).Return(&service.ServiceGetOut{
		ServiceType: "kafka",
		State:       service.ServiceStateTypeRunning,
		UserConfig:  map[string]any{"schema_registry": true},
	}, nil)
	t.Cleanup(func() { protocore.SharedCache.ForgetService(projectName, serviceName) })
	return client, map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
	}
}

func testAccKafkaSchemaConfigurationBlock(projectExpr, serviceExpr, attributes string) string {
	return fmt.Sprintf(`
resource "aiven_kafka_schema_configuration" "foo" {
  project      = %s
  service_name = %s
  %s
}`, projectExpr, serviceExpr, attributes)
}

func testAccKafkaSchemaConfigurationConfig(projectName, serviceName, attributes string) string {
	return testAccKafkaSchemaConfigurationBlock(strconv.Quote(projectName), strconv.Quote(serviceName), attributes)
}
