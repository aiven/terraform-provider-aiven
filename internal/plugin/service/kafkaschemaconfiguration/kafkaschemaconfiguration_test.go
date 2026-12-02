package kafkaschemaconfiguration_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/avast/retry-go"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

const resourceName = "aiven_kafka_schema_configuration.foo"

func TestAccAivenKafkaSchemaConfiguration_basic(t *testing.T) {
	const (
		backward = `compatibility_level = "BACKWARD"`
		forward  = `compatibility_level = "FORWARD"`
		timeout  = `timeouts { update = "2m" }`
	)
	projectName := acc.ProjectName()
	serviceName := "test-acc-sr-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	var client avngen.Client
	waitForLevel := func(ctx context.Context, want kafkaschemaregistry.CompatibilityType) error {
		return retry.Do(
			func() error {
				level, err := client.ServiceSchemaRegistryGlobalConfigGet(ctx, projectName, serviceName)
				if err != nil {
					return err
				}
				if level != want {
					return fmt.Errorf("expected registry level %q, got %q", want, level)
				}
				return nil
			},
			retry.Context(ctx), retry.Attempts(30), retry.Delay(2*time.Second),
			retry.DelayType(retry.FixedDelay), retry.LastErrorOnly(true),
		)
	}
	checkWrittenLevel := func(want kafkaschemaregistry.CompatibilityType) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(resourceName, "compatibility_level", string(want)),
			func(*terraform.State) error { return waitForLevel(t.Context(), want) },
		)
	}

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() {
			acc.TestAccPreCheck(t)
			var err error
			client, err = acc.GetTestGenAivenClient()
			require.NoError(t, err)
		},
		ProtoV6ProviderFactories:  acc.TestProtoV6ProviderFactories,
		PreventPostDestroyRefresh: true,
		CheckDestroy:              testAccCheckAivenKafkaSchemaConfigurationResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccKafkaSchemaConfigurationResource(serviceName, true, backward),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", projectName),
					resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
					resource.TestCheckResourceAttr(resourceName, "compatibility_level", "BACKWARD"),
				),
			},
			{
				Config: testAccKafkaSchemaConfigurationResource(serviceName, true, forward),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate)},
				},
				Check: checkWrittenLevel(kafkaschemaregistry.CompatibilityTypeForward),
			},
			{
				Config: testAccKafkaSchemaConfigurationResource(serviceName, false, ""),
			},
			{
				// Create without a level keeps the registry default.
				Config: testAccKafkaSchemaConfigurationResource(serviceName, true, ""),
				Check:  resource.TestCheckResourceAttr(resourceName, "compatibility_level", "BACKWARD"),
			},
			{
				Config: testAccKafkaSchemaConfigurationResource(serviceName, true, timeout),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					acc.ExpectOnlyAttributesChanged(resourceName, "timeouts"),
					// Change the registry after Terraform saves its timeout-only plan.
					afterSavedPlan(func(ctx context.Context) error {
						_, err := client.ServiceSchemaRegistryGlobalConfigPut(ctx, projectName, serviceName, &kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn{
							Compatibility: kafkaschemaregistry.CompatibilityTypeFull,
						})
						if err != nil {
							return err
						}
						return waitForLevel(ctx, kafkaschemaregistry.CompatibilityTypeFull)
					}),
				}},
				Check: func(*terraform.State) error {
					return waitForLevel(t.Context(), kafkaschemaregistry.CompatibilityTypeFull)
				},
			},
			{
				// Ordinary refresh must see FULL and plan to restore the configured BACKWARD.
				Config: testAccKafkaSchemaConfigurationResource(serviceName, true, backward+"\n  "+timeout),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					acc.ExpectOnlyAttributesChanged(resourceName, "compatibility_level"),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", projectName),
					resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
					checkWrittenLevel(kafkaschemaregistry.CompatibilityTypeBackward),
				),
			},
		},
	})
}

func TestAccAivenKafkaSchemaConfiguration_backwardCompat(t *testing.T) {
	projectName := acc.ProjectName()
	serviceName := acc.RandName("kafka")
	datasourceName := "data.aiven_kafka_schema_configuration.config"

	serviceIsReady := acc.CreateTestService(
		t,
		projectName,
		serviceName,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
		acc.WithUserConfig(map[string]any{"schema_registry": true}),
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() { acc.TestAccPreCheck(t) },
		Steps: acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
			PreConfig: func() { require.NoError(t, <-serviceIsReady) },
			TFConfig:  testAccKafkaSchemaConfigurationBackwardCompatConfig(projectName, serviceName),
			Checks: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr(resourceName, "project", projectName),
				resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
				resource.TestCheckResourceAttr(resourceName, "compatibility_level", "FORWARD"),
				resource.TestCheckResourceAttr(datasourceName, "compatibility_level", "FORWARD"),
			),
		}),
	})
}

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
	t.Cleanup(func() { schemautil.ServiceReadyForget(projectName, serviceName) })
	return client, map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
	}
}

type afterSavedPlan func(context.Context) error

func (f afterSavedPlan) CheckPlan(ctx context.Context, _ plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	resp.Error = f(ctx)
}

func testAccCheckAivenKafkaSchemaConfigurationResourceDestroy(_ *terraform.State) error {
	return nil
}

// testAccKafkaSchemaConfigurationResource adds the schema configuration only with the registry enabled.
func testAccKafkaSchemaConfigurationResource(serviceName string, schemaRegistry bool, attributes string) string {
	config := fmt.Sprintf(`
data "aiven_project" "foo" {
  project = "%s"
}

resource "aiven_kafka" "bar" {
  project                 = data.aiven_project.foo.project
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = %q
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    schema_registry = %t
    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}
`, acc.ProjectName(), serviceName, schemaRegistry)

	if !schemaRegistry {
		return config
	}
	return config + testAccKafkaSchemaConfigurationBlock("data.aiven_project.foo.project", "aiven_kafka.bar.service_name", attributes)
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

func testAccKafkaSchemaConfigurationBackwardCompatConfig(projectName, serviceName string) string {
	return testAccKafkaSchemaConfigurationConfig(projectName, serviceName, `compatibility_level = "FORWARD"`) + `
data "aiven_kafka_schema_configuration" "config" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
}
`
}
