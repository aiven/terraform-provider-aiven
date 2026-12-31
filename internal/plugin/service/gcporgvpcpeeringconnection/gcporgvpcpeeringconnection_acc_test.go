package gcporgvpcpeeringconnection_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/aiven/go-client-codegen/handler/organizationvpc"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/template"
	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

const (
	gcpOrgVPCPeeringResource = "aiven_gcp_org_vpc_peering_connection"
	organizationVPCResource  = "aiven_organization_vpc"
)

// TestAccAivenGCPOrgVPCPeeringConnection tests the GCP VPC peering connection resource functionality.
// Since creating a real GCP VPC peering connection in CI requires valid GCP credentials, this test:
// 1. Sets up a test environment with an invalid GCP project ID and VPC ID
// 2. Attempts to create an Aiven VPC and a peering connection
// 3. Validates that the creation fails with the expected error due to invalid GCP project ID
func TestAccAivenGCPOrgVPCPeeringConnection(t *testing.T) {
	var (
		orgName      = acc.OrganizationName()
		templBuilder = template.InitializeTemplateStore(t).NewBuilder()
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckGCPOrgVPCPeeringResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: templBuilder.
					AddDataSource("aiven_organization", map[string]any{
						"resource_name": "foo",
						"name":          orgName,
					}).
					AddResource(organizationVPCResource, map[string]any{
						"resource_name":         "test_org_vpc",
						"organization_id":       template.Reference("data.aiven_organization.foo.id"),
						"cloud_name":            "google-europe-west10",
						"network_cidr":          "10.0.0.0/24",
						"organization_vpc_name": "test organization VPC",
					}).
					AddResource(gcpOrgVPCPeeringResource, map[string]any{
						"resource_name":       "test_org_vpc_peering",
						"organization_id":     template.Reference("data.aiven_organization.foo.id"),
						"organization_vpc_id": template.Reference("aiven_organization_vpc.test_org_vpc.organization_vpc_id"),
						"gcp_project_id":      template.Literal("wrong_project_id"),
						"peer_vpc":            template.Literal("wrong_peer_vpc"),
					}).MustRender(t),
				ExpectError: regexp.MustCompile(`peer_cloud_account must be a\s+valid GCP project ID`), // Expected error due to invalid GCP arguments
			},
		},
	})
}

func TestAccAivenGCPOrgVPCPeeringConnectionFull(t *testing.T) {
	var (
		orgName   = acc.OrganizationName()
		gcpRegion = "europe-west10"
	)

	var (
		gcpProject   = acc.RequireEnvVars(t, "GOOGLE_PROJECT")["GOOGLE_PROJECT"]
		resourceName = fmt.Sprintf("%s.%s", gcpOrgVPCPeeringResource, "test_peering")

		serviceName = acc.RandName("peering")

		// Register the templates needed for this test
		templBuilder = template.InitializeTemplateStore(t).NewBuilder()
	)

	var identityImport acc.IdentityImportVersionCheck
	resource.ParallelTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		CheckDestroy:             testAccCheckGCPOrgVPCPeeringResourceDestroy,
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"google": {
				Source:            "hashicorp/google",
				VersionConstraint: "=6.15.0",
			},
		},
		Steps: []resource.TestStep{
			{
				Config: templBuilder.
					AddTemplate("gcp_provider", map[string]any{
						"gcp_project": gcpProject,
						"gcp_region":  gcpRegion,
					}).
					AddDataSource("aiven_organization", map[string]any{
						"resource_name": "foo",
						"name":          orgName,
					}).
					AddResource("google_compute_network", map[string]any{
						"resource_name":           "example",
						"network_name":            fmt.Sprintf("%s-vpc", serviceName),
						"auto_create_subnetworks": false,
					}).
					AddResource(organizationVPCResource, map[string]any{
						"resource_name":         "example",
						"organization_id":       template.Reference("data.aiven_organization.foo.id"),
						"cloud_name":            fmt.Sprintf("google-%s", gcpRegion),
						"network_cidr":          "10.0.0.0/24",
						"organization_vpc_name": "test organization VPC",
					}).
					AddResource(gcpOrgVPCPeeringResource, map[string]any{
						"resource_name":       "test_peering",
						"organization_id":     template.Reference("data.aiven_organization.foo.id"),
						"organization_vpc_id": template.Reference("aiven_organization_vpc.example.organization_vpc_id"),
						"gcp_project_id":      template.Literal(gcpProject),
						"peer_vpc":            template.Reference("google_compute_network.example.name"),
					}).MustRender(t),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(resourceName, "organization_id", "data.aiven_organization.foo", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "organization_vpc_id", "aiven_organization_vpc.example", "organization_vpc_id"),
					resource.TestCheckResourceAttr(resourceName, "gcp_project_id", gcpProject),
					resource.TestCheckResourceAttrPair(resourceName, "peer_vpc", "google_compute_network.example", "name"),
					resource.TestCheckResourceAttrSet(resourceName, "state"),
					resource.TestCheckResourceAttrSet(resourceName, "self_link"),
				),
			},
			{
				// importing the resource
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName: resourceName, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			},
		},
	})
}

func TestAccAivenGCPOrgVPCPeeringConnection_backwardCompat(t *testing.T) {
	gcpProject := acc.RequireEnvVars(t, "GOOGLE_PROJECT")["GOOGLE_PROJECT"]
	resourceName := gcpOrgVPCPeeringResource + ".test_peering"
	// The old version doesn't have organization_vpc_name.
	oldConfig := testAccGCPOrgVPCPeeringBackwardCompatConfig(acc.OrganizationName(), gcpProject, "")
	config := testAccGCPOrgVPCPeeringBackwardCompatConfig(acc.OrganizationName(), gcpProject, `organization_vpc_name = "test organization VPC"`)
	checks := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrSet(resourceName, "organization_id"),
		resource.TestCheckResourceAttrSet(resourceName, "organization_vpc_id"),
		resource.TestCheckResourceAttr(resourceName, "gcp_project_id", gcpProject),
		resource.TestCheckResourceAttr(resourceName, "peer_vpc", "default"),
		resource.TestCheckResourceAttrSet(resourceName, "state"),
		resource.TestCheckResourceAttrSet(resourceName, "self_link"),
	)

	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		TFConfig: oldConfig, OldProviderVersion: "4.60.0", Checks: checks,
	})
	var identityImport acc.IdentityImportVersionCheck
	steps[1].Config = config
	steps[1].ConfigPlanChecks.PreApply = []plancheck.PlanCheck{
		plancheck.ExpectResourceAction("aiven_organization_vpc.example", plancheck.ResourceActionUpdate),
		plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionNoop),
	}
	rollback := acc.ProviderRollbackSteps(t, steps[0], steps[1], &identityImport)
	rollback[0].Config = oldConfig
	steps = append(steps, rollback...)
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:               func() { acc.TestAccPreCheck(t) },
		CheckDestroy:           testAccCheckGCPOrgVPCPeeringResourceDestroy,
		Steps:                  steps,
	})
}

func testAccGCPOrgVPCPeeringBackwardCompatConfig(orgName, gcpProject, vpcNameAttr string) string {
	return fmt.Sprintf(`
data "aiven_organization" "foo" {
  name = %[1]q
}

resource "aiven_organization_vpc" "example" {
  organization_id = data.aiven_organization.foo.id
  cloud_name      = "google-europe-west10"
  network_cidr    = "10.0.0.0/24"
  %[3]s
}

resource "aiven_gcp_org_vpc_peering_connection" "test_peering" {
  organization_id     = data.aiven_organization.foo.id
  organization_vpc_id = aiven_organization_vpc.example.organization_vpc_id
  gcp_project_id      = %[2]q
  peer_vpc            = "default"
}
`, orgName, gcpProject, vpcNameAttr)
}

func testAccCheckGCPOrgVPCPeeringResourceDestroy(s *terraform.State) error {
	ctx := context.Background()

	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return fmt.Errorf("error initializing Aiven client: %w", err)
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != gcpOrgVPCPeeringResource {
			continue
		}

		orgID, vpcID, cloudAcc, peerVPC, err := schemautil.SplitResourceID4(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error parsing GCP peering VPC ID: %q. %w", rs.Primary.ID, err)
		}

		orgVPC, err := c.OrganizationVpcGet(ctx, orgID, vpcID)
		if common.IsCritical(err) {
			return fmt.Errorf("error fetching VPC (%q): %w", orgID, err)
		}

		if orgVPC == nil {
			return nil // Peering connection was deleted with the VPC
		}

		var pc *organizationvpc.OrganizationVpcGetPeeringConnectionOut
		for i := range orgVPC.PeeringConnections {
			p := &orgVPC.PeeringConnections[i]
			if p.PeerCloudAccount == cloudAcc && p.PeerVpc == peerVPC {
				pc = p
				break
			}
		}

		if pc != nil && pc.State != "DELETED" {
			connectionID := "<missing>"
			if pc.PeeringConnectionId != nil {
				connectionID = *pc.PeeringConnectionId
			}
			return fmt.Errorf("peering connection %q still exists", connectionID)
		}
	}

	return nil
}
