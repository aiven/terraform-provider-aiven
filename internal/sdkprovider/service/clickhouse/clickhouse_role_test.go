package clickhouse_test

import (
	"context"
	"fmt"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
	"github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/clickhouse"
)

func TestAccAivenClickhouseRole(t *testing.T) {
	serviceName := fmt.Sprintf("test-acc-ch-%s", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
	projectName := acc.ProjectName()
	resourceName := "aiven_clickhouse_role.foo"

	manifest := fmt.Sprintf(`
resource "aiven_clickhouse" "bar" {
  project                 = "%s"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-16"
  service_name            = "%s"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}

resource "aiven_clickhouse_role" "foo" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = "writer"
}`, projectName, serviceName)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAivenClickhouseRoleResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: manifest,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "service_name", serviceName),
					resource.TestCheckResourceAttr(resourceName, "project", projectName),
					resource.TestCheckResourceAttr(resourceName, "role", "writer"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Role deleted outside Terraform is removed from the state and created again
				PreConfig: func() {
					require.NoError(
						t,
						clickhouse.DropRole(
							context.Background(),
							acc.GetTestAivenClient(),
							projectName,
							serviceName,
							"writer",
						),
					)
				},
				Config: manifest,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionCreate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "role", "writer"),
				),
			},
		},
	})
}

func testAccCheckAivenClickhouseRoleResourceDestroy(s *terraform.State) error {
	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}

	ctx := context.Background()

	// loop through the resources in state, verifying each aiven_clickhouse_role is destroyed
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "aiven_clickhouse_role" {
			continue
		}

		projectName, serviceName, roleName, err := schemautil.SplitResourceID3(rs.Primary.ID)
		if err != nil {
			return err
		}

		if exists, err := clickhouse.RoleExists(ctx, c, projectName, serviceName, roleName); err != nil {
			if avngen.IsNotFound(err) {
				continue
			}
			return fmt.Errorf("unable to check if role '%s' still exists: %w", roleName, err)
		} else if exists {
			return fmt.Errorf("role '%s' still exists", roleName)
		}
	}
	return nil
}
