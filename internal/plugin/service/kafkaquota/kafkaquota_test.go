package kafkaquota_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafka"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/samber/lo"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

const kafkaQuotaResource = "aiven_kafka_quota"

// Changing the selector replaces the quota. Reject known bad inputs before
// Terraform deletes the previous limit.
func TestQuotaPlanValidation(t *testing.T) {
	t.Parallel()

	const config = `
resource "aiven_kafka_quota" "limit" {
  project      = "project"
  service_name = "kafka"
  client_id    = %q
  %s
}
`
	for _, tc := range []struct {
		name, client, rate, wantError string
	}{
		{"empty client", "", "consumer_byte_rate = 1", "client_id string length must be between 1 and 255"},
		{"consumer", "new", "consumer_byte_rate = -1", "consumer_byte_rate must be non-negative"},
		{"producer", "new", "producer_byte_rate = -1", "producer_byte_rate must be non-negative"},
		{"negative percentage", "new", "request_percentage = -0.5", "request_percentage must be between 0 and 100"},
		{"percentage overflow", "new", "request_percentage = 100.5", "request_percentage must be between 0 and 100"},
		{"zero only", "new", "producer_byte_rate = 0", "at least one positive rate"},
		{"all zero", "new", "producer_byte_rate = 0\n  request_percentage = 0\n  consumer_byte_rate = 0", "at least one positive rate"},
		{"zero and positive", "new", "producer_byte_rate = 0\n  request_percentage = 10", ""},
		{"fraction", "new", "request_percentage = 0.5", ""},
		{"maximum", "new", "request_percentage = 100", ""},
		{"unknown", "new", "consumer_byte_rate = terraform_data.rate.output", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			step := resource.TestStep{
				PlanOnly: true, Config: fmt.Sprintf(config, tc.client, tc.rate), ExpectNonEmptyPlan: tc.wantError == "",
			}
			if tc.wantError != "" {
				step.ExpectError = regexp.MustCompile(tc.wantError)
			}
			if tc.name == "unknown" {
				step.Config += `resource "terraform_data" "rate" { input = 20 }`
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acc.NoopProviderServer(),
				Steps:                    []resource.TestStep{step},
			})
		})
	}
}

func TestAccAivenKafkaQuota(t *testing.T) {
	projectName := acc.ProjectName()
	randName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	serviceName := fmt.Sprintf("test-acc-sr-%s", randName)
	user := fmt.Sprintf("acc_test_user_%s", randName)
	clientID := fmt.Sprintf("acc_test_client_%s", randName)

	serviceIsReady := acc.CreateTestService(
		t,
		projectName,
		serviceName,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
	)

	t.Run("backward_compat", func(t *testing.T) {
		u1 := fmt.Sprintf("%s_1", user)
		c1 := fmt.Sprintf("%s_1", clientID)
		u2 := fmt.Sprintf("%s_2", user)
		c3 := fmt.Sprintf("%s_3", clientID)

		resource.ParallelTest(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			Steps: acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
				PreConfig: func() { require.NoError(t, <-serviceIsReady) },
				TFConfig:  testAccKafkaQuotaBackwardCompatConfig(projectName, serviceName, u1, c1, u2, c3),
				Checks: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "id", protocore.BuildResourceID(projectName, serviceName, c1, u1)),
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.user_only", kafkaQuotaResource), "id", protocore.BuildResourceID(projectName, serviceName, "", u2)),
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.client_only", kafkaQuotaResource), "id", protocore.BuildResourceID(projectName, serviceName, c3, "")),
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "4000"),
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.user_only", kafkaQuotaResource), "request_percentage", "20.22"),
					resource.TestCheckResourceAttr(fmt.Sprintf("%s.client_only", kafkaQuotaResource), "producer_byte_rate", "2000"),
					resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.user_only", kafkaQuotaResource), "client_id"),
					resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.client_only", kafkaQuotaResource), "user"),
				),
			}),
		})
	})

	t.Run("basic", func(t *testing.T) {
		resource.Test(t, resource.TestCase{
			PreCheck: func() {
				acc.TestAccPreCheck(t)
				require.NoError(t, <-serviceIsReady)
			},
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			CheckDestroy:             testAccCheckAivenKafkaQuotaDestroy,
			Steps: []resource.TestStep{
				{
					Config: testAccKafkaQuotaFullConfig(
						projectName, serviceName, user, clientID,
						1000, 1000, 101,
					),
					ExpectError: regexp.MustCompile(`101\s+is\s+greater\s+than\s+the\s+maximum\s+of\s+100`),
				},
				{
					Config: testAccKafkaQuotaMissingIdentityConfig(projectName, serviceName),
					ExpectError: regexp.MustCompile(
						`At\s+least\s+one\s+attribute\s+out\s+of\s+\[\S*client_id\S*user\S*\]\s+must\s+be\s+specified`,
					),
				},
				{
					Config: testAccKafkaQuotaFullConfig(projectName, serviceName, user, clientID, 1000, 1000, 10),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "project", projectName),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "service_name", serviceName),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "user", user),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "client_id", clientID),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "1000"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate", "1000"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "request_percentage", "10"),
					),
				},
				{
					Config:             testAccKafkaQuotaFullConfig(projectName, serviceName, user, clientID, 1000, 1000, 10),
					PlanOnly:           true,
					ExpectNonEmptyPlan: false,
				},
				{
					Config:             testAccKafkaQuotaFullConfig(projectName, serviceName, user, clientID, 2000, 2000, 100),
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
				{
					Config: testAccKafkaQuotaFullConfig(projectName, serviceName, user, clientID, 3000, 3000, 10),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.full", kafkaQuotaResource), plancheck.ResourceActionUpdate),
							acc.ExpectOnlyAttributesChanged(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "producer_byte_rate"),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "id", protocore.BuildResourceID(projectName, serviceName, clientID, user)),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "3000"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate", "3000"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "request_percentage", "10"),
					),
				},
				{
					// Removes a rate: the limit is lifted, the other rates are kept.
					Config: testAccKafkaQuotaNoProducerConfig(projectName, serviceName, user, clientID, 3000, 10),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.full", kafkaQuotaResource), plancheck.ResourceActionUpdate),
							acc.ExpectOnlyAttributesChanged(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate"),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "id", protocore.BuildResourceID(projectName, serviceName, clientID, user)),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "3000"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "request_percentage", "10"),
						testAccCheckKafkaQuotaRates(fmt.Sprintf("%s.full", kafkaQuotaResource), lo.ToPtr(3000.0), nil, lo.ToPtr(10.0)),
					),
				},
				{
					// Removes a rate and changes another one in the same update.
					Config: testAccKafkaQuotaPercentageOnlyConfig(projectName, serviceName, user, clientID, 20),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.full", kafkaQuotaResource), plancheck.ResourceActionUpdate),
							acc.ExpectOnlyAttributesChanged(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate", "request_percentage"),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "request_percentage", "20"),
						testAccCheckKafkaQuotaRates(fmt.Sprintf("%s.full", kafkaQuotaResource), nil, nil, lo.ToPtr(20.0)),
					),
				},
				{
					// Only the timeouts change, the rest of the state stays.
					Config: fmt.Sprintf(`
resource "aiven_kafka_quota" "full" {
  project            = %[1]q
  service_name       = %[2]q
  user               = %[3]q
  client_id          = %[4]q
  request_percentage = 20

  timeouts {
    update = "21m"
  }
}`, projectName, serviceName, user, clientID),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.full", kafkaQuotaResource), plancheck.ResourceActionUpdate),
							acc.ExpectOnlyAttributesChanged(fmt.Sprintf("%s.full", kafkaQuotaResource), "timeouts"),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "consumer_byte_rate"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "producer_byte_rate"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "request_percentage", "20"),
						testAccCheckKafkaQuotaRates(fmt.Sprintf("%s.full", kafkaQuotaResource), nil, nil, lo.ToPtr(20.0)),
					),
				},
				{
					Config: testAccKafkaQuotaFullConfig(
						projectName, serviceName, fmt.Sprintf("%s_updated", user), clientID, 3000, 3000, 10,
					),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectNonEmptyPlan(),
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.full", kafkaQuotaResource), plancheck.ResourceActionReplace),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.full", kafkaQuotaResource), "user", fmt.Sprintf("%s_updated", user)),
					),
				},
				{
					Config: testAccKafkaQuotaConsumerOnlyConfig(projectName, serviceName, user, clientID, 100),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "consumer_byte_rate", "100"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "producer_byte_rate"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "request_percentage"),
					),
				},
				{
					Config: testAccKafkaQuotaConsumerOnlyConfig(projectName, serviceName, user, clientID, 3000),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectResourceAction(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), plancheck.ResourceActionUpdate),
							acc.ExpectOnlyAttributesChanged(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "consumer_byte_rate"),
						},
					},
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "consumer_byte_rate", "3000"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "producer_byte_rate"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.byte_rate", kafkaQuotaResource), "request_percentage"),
					),
				},
				{
					Config: testAccKafkaQuotaMultiConfig(projectName, serviceName, user, clientID),
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.new_full", kafkaQuotaResource), "request_percentage", "40.5"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.user", kafkaQuotaResource), "request_percentage", "20.22"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.user", kafkaQuotaResource), "client_id"),
						resource.TestCheckResourceAttr(fmt.Sprintf("%s.client", kafkaQuotaResource), "producer_byte_rate", "2000"),
						resource.TestCheckNoResourceAttr(fmt.Sprintf("%s.client", kafkaQuotaResource), "user"),
					),
				},
				{
					// PROJECT/SERVICE_NAME/CLIENT_ID/USER
					ResourceName:      fmt.Sprintf("%s.new_full", kafkaQuotaResource),
					ImportState:       true,
					ImportStateVerify: true,
				},
				{
					// PROJECT/SERVICE_NAME//USER
					ResourceName:      fmt.Sprintf("%s.user", kafkaQuotaResource),
					ImportState:       true,
					ImportStateVerify: true,
				},
				{
					// PROJECT/SERVICE_NAME/CLIENT_ID/
					ResourceName:      fmt.Sprintf("%s.client", kafkaQuotaResource),
					ImportState:       true,
					ImportStateVerify: true,
				},
			},
		})
	})
}

func testAccKafkaQuotaFullConfig(project, service, user, clientID string, consumer, producer int, pct float64) string {
	return fmt.Sprintf(`
resource "%s" "full" {
  project            = %q
  service_name       = %q
  user               = %q
  client_id          = %q
  consumer_byte_rate = %d
  producer_byte_rate = %d
  request_percentage = %g
}
`, kafkaQuotaResource, project, service, user, clientID, consumer, producer, pct)
}

func testAccKafkaQuotaMissingIdentityConfig(project, service string) string {
	return fmt.Sprintf(`
resource "%s" "full" {
  project            = %q
  service_name       = %q
  consumer_byte_rate = 1000
  producer_byte_rate = 1000
  request_percentage = 10
}
`, kafkaQuotaResource, project, service)
}

func testAccKafkaQuotaNoProducerConfig(project, service, user, clientID string, consumer int, pct float64) string {
	return fmt.Sprintf(`
resource "%s" "full" {
  project            = %q
  service_name       = %q
  user               = %q
  client_id          = %q
  consumer_byte_rate = %d
  request_percentage = %g
}
`, kafkaQuotaResource, project, service, user, clientID, consumer, pct)
}

func testAccKafkaQuotaPercentageOnlyConfig(project, service, user, clientID string, pct float64) string {
	return fmt.Sprintf(`
resource "%s" "full" {
  project            = %q
  service_name       = %q
  user               = %q
  client_id          = %q
  request_percentage = %g
}
`, kafkaQuotaResource, project, service, user, clientID, pct)
}

func testAccKafkaQuotaConsumerOnlyConfig(project, service, user, clientID string, consumer int) string {
	return fmt.Sprintf(`
resource "%s" "byte_rate" {
  project            = %q
  service_name       = %q
  user               = %q
  client_id          = %q
  consumer_byte_rate = %d
}
`, kafkaQuotaResource, project, service, user, clientID, consumer)
}

func testAccKafkaQuotaMultiConfig(project, service, user, clientID string) string {
	return fmt.Sprintf(`
resource "%s" "new_full" {
  project            = %q
  service_name       = %q
  user               = "%s_1"
  client_id          = "%s_1"
  consumer_byte_rate = 4000
  producer_byte_rate = 4000
  request_percentage = 40.5
}

resource "%s" "user" {
  project            = %q
  service_name       = %q
  user               = "%s_2"
  request_percentage = 20.22
}

resource "%s" "client" {
  project            = %q
  service_name       = %q
  client_id          = "%s_3"
  producer_byte_rate = 2000
}
`, kafkaQuotaResource, project, service, user, clientID,
		kafkaQuotaResource, project, service, user,
		kafkaQuotaResource, project, service, clientID)
}

func testAccKafkaQuotaBackwardCompatConfig(project, service, u1, c1, u2, c3 string) string {
	return fmt.Sprintf(`
resource "%s" "full" {
  project            = %q
  service_name       = %q
  user               = %q
  client_id          = %q
  consumer_byte_rate = 4000
  producer_byte_rate = 4000
  request_percentage = 40.5
}

resource "%s" "user_only" {
  project            = %q
  service_name       = %q
  user               = %q
  request_percentage = 20.22
}

resource "%s" "client_only" {
  project            = %q
  service_name       = %q
  client_id          = %q
  producer_byte_rate = 2000
}
`, kafkaQuotaResource, project, service, u1, c1,
		kafkaQuotaResource, project, service, u2,
		kafkaQuotaResource, project, service, c3)
}

func testAccCheckAivenKafkaQuotaDestroy(s *terraform.State) error {
	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return fmt.Errorf("failed to instantiate GenAiven client: %w", err)
	}
	ctx := context.Background()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != kafkaQuotaResource {
			continue
		}

		_, err = testAccDescribeKafkaQuota(ctx, c, rs.Primary.ID)
		if err != nil {
			if !common.IsCritical(err) {
				continue
			}
			return err
		}

		return fmt.Errorf("kafka quota %q still exists", rs.Primary.ID)
	}

	return nil
}

func testAccDescribeKafkaQuota(ctx context.Context, c avngen.Client, id string) (*kafka.ServiceKafkaQuotaDescribeOut, error) {
	p, sn, cID, u, err := schemautil.SplitResourceID4(id)
	if err != nil {
		return nil, fmt.Errorf("error splitting resource ID: %w", err)
	}

	var params [][2]string
	if u != "" {
		params = append(params, kafka.ServiceKafkaQuotaDescribeUser(u))
	}
	if cID != "" {
		params = append(params, kafka.ServiceKafkaQuotaDescribeClientId(cID))
	}
	return c.ServiceKafkaQuotaDescribe(ctx, p, sn, params...)
}

// testAccCheckKafkaQuotaRates checks the rates the API returns: nil is a rate that isn't set.
func testAccCheckKafkaQuotaRates(name string, consumer, producer, pct *float64) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("resource %q not found in the state", name)
		}

		c, err := acc.GetTestGenAivenClient()
		if err != nil {
			return fmt.Errorf("failed to instantiate GenAiven client: %w", err)
		}

		rsp, err := testAccDescribeKafkaQuota(context.Background(), c, rs.Primary.ID)
		if err != nil {
			return err
		}

		rates := map[string][2]*float64{
			"consumer_byte_rate": {consumer, rsp.ConsumerByteRate},
			"producer_byte_rate": {producer, rsp.ProducerByteRate},
			"request_percentage": {pct, rsp.RequestPercentage},
		}
		for k, v := range rates {
			want, got := v[0], v[1]
			if (want == nil) != (got == nil) || lo.FromPtr(want) != lo.FromPtr(got) {
				return fmt.Errorf("kafka quota %q: %s is %s, want %s", rs.Primary.ID, k, fmtRate(got), fmtRate(want))
			}
		}
		return nil
	}
}

func fmtRate(v *float64) string {
	if v == nil {
		return "not set"
	}
	return fmt.Sprintf("%g", *v)
}
