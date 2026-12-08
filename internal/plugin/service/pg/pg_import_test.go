package pg_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/assert"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
)

func TestAccAivenPG_import(t *testing.T) {
	resourceName := "aiven_pg.main"
	projectName := acc.ProjectName()
	rName := acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             acc.TestAccCheckAivenServiceResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPGImportResource(projectName, rName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project", projectName),
					resource.TestCheckResourceAttr(resourceName, "service_name", fmt.Sprintf("test-acc-sr-%s-main", rName)),
				),
			},
			{
				Config:       testAccPGImportResource(projectName, rName),
				ResourceName: resourceName,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[resourceName]
					if !ok {
						return "", fmt.Errorf("expected resource '%s' to be present in the state", resourceName)
					}
					return rs.Primary.ID, nil
				},
				ImportStateCheck: func(s []*terraform.InstanceState) error {
					assert := assert.New(t)
					if !assert.Len(s, 1, "expected only one instance to be imported") {
						return fmt.Errorf("state: %#v", s)
					}
					attributes := s[0].Attributes
					assert.Equal(projectName, attributes["project"])
					assert.Equal("google-europe-west1", attributes["cloud_name"])
					assert.Equal("startup-4", attributes["plan"])
					assert.Equal(fmt.Sprintf("test-acc-sr-%s-main", rName), attributes["service_name"])
					assert.Equal("monday", attributes["maintenance_window_dow"])
					assert.Equal("10:00:00", attributes["maintenance_window_time"])
					assert.Equal("30GiB", attributes["additional_disk_space"])
					assert.Equal("pgimporttest@aiven.io", attributes["tech_emails.0.email"])
					assert.Equal("test-key", attributes["tag.0.key"])
					assert.Equal("test-value", attributes["tag.0.value"])
					assert.Equal(fmt.Sprintf("%s/test-acc-sr-%s-main", projectName, rName), s[0].ID)
					return nil
				},
			},
		},
	})
}

func testAccPGImportResource(project string, name string) string {
	return fmt.Sprintf(`
data "aiven_project" "foo" {
  project = "%s"
}

resource "aiven_pg" "main" {
  project                 = data.aiven_project.foo.project
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = "test-acc-sr-%s-main"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
  additional_disk_space   = "30GiB"

  tech_emails {
    email = "pgimporttest@aiven.io"
  }

  tag {
    key   = "test-key"
    value = "test-value"
  }
}

resource "aiven_pg" "read_replica" {
  project                 = data.aiven_project.foo.project
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = "test-acc-sr-%s-read-replica"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
  additional_disk_space   = "30GiB"

  service_integrations {
    source_service_name = aiven_pg.main.service_name
    integration_type    = "read_replica"
  }
}
`, project, name, name)
}

// The SDKv2-created services also exercise importing an existing PostgreSQL fork.
func TestAccAivenPG_importFork_backwardCompat(t *testing.T) {
	t.Setenv(resource.EnvTfAccProviderNamespace, "aiven")
	const source, fork = "aiven_pg.source", "aiven_pg.fork"
	const parent = source + ".service_name"
	name := acc.RandName("pg")
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		OldProviderVersion: "4.68.0", // Last release with the SDKv2 aiven_pg resource.
		TFConfig:           testAccPGForkConfig(name, "", parent),
		ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
			pgInPlaceUpgrade{},
			plancheck.ExpectKnownValue(fork, tfjsonpath.New("pg_user_config").AtSliceIndex(0).AtMapKey("pg_version"), knownvalue.StringExact("16")),
			plancheck.ExpectKnownValue(fork, tfjsonpath.New("pg").AtSliceIndex(0).AtMapKey("uri"), knownvalue.NotNull()),
			plancheck.ExpectResourceAction(source, plancheck.ResourceActionUpdate),
			plancheck.ExpectKnownValue(source, tfjsonpath.New("pg_user_config"), knownvalue.ListSizeExact(0)),
			plancheck.ExpectKnownValue(source, tfjsonpath.New("pg").AtSliceIndex(0).AtMapKey("uri"), knownvalue.NotNull()),
		}},
		Checks: resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(source, "state", "RUNNING"),
			resource.TestCheckResourceAttrPair(fork, "pg_user_config.0.service_to_fork_from", source, "service_name"),
			resource.TestCheckResourceAttr(fork, "pg_user_config.0.pg_version", "16"),
		),
	})
	// Pin the source's major version at creation so the fork can request it regardless of the cloud default.
	// The SDK then writes the source state from the same configuration used by the Framework.
	create := steps[0]
	create.Config = testAccPGForkConfig(name, `pg_user_config { pg_version = "16" }`, parent)
	steps[0].Check = resource.ComposeTestCheckFunc(steps[0].Check, resource.TestCheckResourceAttr(source, "pg_user_config.#", "1"))
	steps[1].PreConfig = func() { cleanupPGsOnFailedUpgrade(t, acc.ProjectName(), name, name+"-src") }
	steps[1].ProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){"aiven": migrationPGProvider}
	steps = append(steps,
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ResourceName:             fork,
			ImportState:              true,
			ImportStateKind:          resource.ImportBlockWithID,
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			Config:                   testAccPGForkConfig(name, "", `"different-source"`),
			PlanOnly:                 true,
			ExpectNonEmptyPlan:       true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPreRefresh: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(fork, plancheck.ResourceActionReplace),
			}},
		},
	)
	resource.Test(t, resource.TestCase{
		PreCheck:               func() { acc.TestAccPreCheck(t) },
		CheckDestroy:           acc.TestAccCheckAivenServiceResourceDestroy,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_5_0)},
		Steps:                  append([]resource.TestStep{create}, steps...),
	})
}

func testAccPGForkConfig(name, sourceOptions, forkSource string) string {
	return fmt.Sprintf(`
resource "aiven_pg" "source" {
  project      = %q
  service_name = %q
  cloud_name   = "google-europe-west1"
  plan         = "startup-4"
  %s
}

resource "aiven_pg" "fork" {
  project      = aiven_pg.source.project
  service_name = %q
  cloud_name   = "google-europe-west1"
  plan         = "startup-4"
  pg_user_config {
    service_to_fork_from = %s
    pg_version           = "16"
  }
}
`, acc.ProjectName(), name+"-src", sourceOptions, name, forkSource)
}

// A state-only migration must leave the running service untouched.
type noPGServiceUpdate struct{ avngen.Client }

func (noPGServiceUpdate) ServiceUpdate(_ context.Context, project, name string, _ *service.ServiceUpdateIn, _ ...[2]string) (*service.ServiceUpdateOut, error) {
	return nil, fmt.Errorf("unexpected ServiceUpdate for %s/%s during state migration", project, name)
}

// SDKv2 may have stored nested API defaults even on a service with configured options.
// Dropping these blocks can produce an in-place update on the first Framework plan.
type pgInPlaceUpgrade struct{}

func (pgInPlaceUpgrade) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, resp *plancheck.CheckPlanResponse) {
	for _, rc := range req.Plan.ResourceChanges {
		actions := rc.Change.Actions
		if !actions.NoOp() && !actions.Update() {
			resp.Error = fmt.Errorf("%s: expected no change or an in-place update during the provider upgrade, got %v", rc.Address, actions)
			return
		}
	}
}

// At this point the published provider has successfully created both services. If the upgrade
// fails before apply, the test harness can fail to decode the SDKv2 state and skip destroy.
func cleanupPGsOnFailedUpgrade(t *testing.T, project string, names ...string) {
	t.Helper()
	t.Logf("Upgrading PostgreSQL services %v in project %s", names, project)
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		client, err := acc.GetTestGenAivenClient()
		if err != nil {
			t.Errorf("getting client to clean up %v in %s: %v", names, project, err)
			return
		}
		for _, name := range names {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			err := client.ServiceDelete(ctx, project, name)
			cancel()
			switch {
			case err == nil:
				t.Logf("Requested deletion of PostgreSQL service %s/%s", project, name)
			case !avngen.IsNotFound(err):
				t.Errorf("cleaning up PostgreSQL service %s/%s: %v", project, name, err)
			}
		}
	})
}

func migrationPGProvider() (tfprotov6.ProviderServer, error) {
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return nil, err
	}
	return providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: noPGServiceUpdate{client}})()
}
