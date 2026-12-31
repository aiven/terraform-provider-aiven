package awsorgvpcpeeringconnection_test

import (
	"context"
	"fmt"
	"os"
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
	awsOrgVPCPeeringResource = "aiven_aws_org_vpc_peering_connection"
	organizationVPCResource  = "aiven_organization_vpc"
)

// TestAccAivenAWSOrgVPCPeeringConnection tests the AWS VPC peering connection resource functionality.
// Since creating a real AWS VPC peering connection in CI is not feasible now, this test:
// 1. Sets up a test environment with a fake AWS account ID and VPC ID
// 2. Attempts to create an Aiven VPC and a peering connection
// 3. Validates that the creation fails with the expected error due to invalid AWS credentials
func TestAccAivenAWSOrgVPCPeeringConnection(t *testing.T) {
	var (
		orgName = acc.OrganizationName()

		templBuilder = template.InitializeTemplateStore(t).NewBuilder().
				AddDataSource("aiven_organization", map[string]any{
				"resource_name": "foo",
				"name":          orgName,
			})

		awsAccountID = "123456789012"          // Fake AWS account ID
		awsVpcID     = "vpc-1a1a111a111a11a11" // Fake AWS VPC ID
		awsRegion    = "eu-west-2"
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAWSOrgVPCPeeringResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: templBuilder.
					AddResource(organizationVPCResource, map[string]any{
						"resource_name":         "test_org_vpc",
						"organization_id":       template.Reference("data.aiven_organization.foo.id"),
						"cloud_name":            fmt.Sprintf("aws-%s", awsRegion),
						"network_cidr":          "10.0.0.0/24",
						"organization_vpc_name": "test organization VPC",
					}).
					AddResource(awsOrgVPCPeeringResource, map[string]any{
						"resource_name":       "test_org_vpc_peering",
						"organization_id":     template.Reference("data.aiven_organization.foo.id"),
						"organization_vpc_id": template.Reference("aiven_organization_vpc.test_org_vpc.organization_vpc_id"),
						"aws_account_id":      template.Literal(awsAccountID),
						"aws_vpc_id":          template.Literal(awsVpcID),
						"aws_vpc_region":      awsRegion,
					}).MustRender(t),
				ExpectError: regexp.MustCompile(`INVALID_SPECIFICATION`), // Expected error due to invalid AWS account ID
			},
		},
	})
}

func TestAccAivenAWSOrgVPCPeeringConnectionFull(t *testing.T) {
	var (
		orgName   = acc.OrganizationName()
		awsRegion = requireAWSConfig(t)
	)

	var (
		resourceName = fmt.Sprintf("%s.%s", awsOrgVPCPeeringResource, "test_peering")
		config       = testAccAWSOrgVPCPeeringConnectionConfig(t, orgName, awsRegion, acc.RandName("peering"), "test organization VPC")
	)

	var identityImport acc.IdentityImportVersionCheck
	resource.ParallelTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		CheckDestroy:             testAccCheckAWSOrgVPCPeeringResourceDestroy,
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders:        awsExternalProvider(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(resourceName, "organization_id", "data.aiven_organization.foo", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "organization_vpc_id", "aiven_organization_vpc.example", "organization_vpc_id"),
					resource.TestCheckResourceAttrPair(resourceName, "aws_account_id", "aws_vpc.example", "owner_id"),
					resource.TestCheckResourceAttrPair(resourceName, "aws_vpc_id", "aws_vpc.example", "id"),
					resource.TestCheckResourceAttr(resourceName, "aws_vpc_region", awsRegion),
					resource.TestCheckResourceAttrSet(resourceName, "peering_connection_id"),
					resource.TestCheckResourceAttrSet(resourceName, "aws_vpc_peering_connection_id"),
					resource.TestCheckResourceAttrSet(resourceName, "state"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.%s.%s", awsOrgVPCPeeringResource, "test_peering"), "organization_id", "data.aiven_organization.foo", "id"),
					resource.TestCheckResourceAttrPair(fmt.Sprintf("data.%s.%s", awsOrgVPCPeeringResource, "test_peering"), "organization_vpc_id", "aiven_organization_vpc.example", "organization_vpc_id"),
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

func TestAccAivenAWSOrgVPCPeeringConnection_backwardCompat(t *testing.T) {
	awsRegion := requireAWSConfig(t)
	resourceName := awsOrgVPCPeeringResource + ".test_peering"
	serviceName := acc.RandName("peering")
	// The old version doesn't have organization_vpc_name.
	oldConfig := testAccAWSOrgVPCPeeringConnectionConfig(t, acc.OrganizationName(), awsRegion, serviceName, "")
	config := testAccAWSOrgVPCPeeringConnectionConfig(t, acc.OrganizationName(), awsRegion, serviceName, "test organization VPC")
	checks := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrSet(resourceName, "organization_id"),
		resource.TestCheckResourceAttrSet(resourceName, "organization_vpc_id"),
		resource.TestCheckResourceAttrPair(resourceName, "aws_account_id", "aws_vpc.example", "owner_id"),
		resource.TestCheckResourceAttrPair(resourceName, "aws_vpc_id", "aws_vpc.example", "id"),
		resource.TestCheckResourceAttr(resourceName, "aws_vpc_region", awsRegion),
		resource.TestCheckResourceAttrSet(resourceName, "peering_connection_id"),
		resource.TestCheckResourceAttrSet(resourceName, "aws_vpc_peering_connection_id"),
		resource.TestCheckResourceAttrSet(resourceName, "state"),
	)
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		TFConfig:           oldConfig,
		OldProviderVersion: "4.60.0",
		Checks:             checks,
	})
	for i := range steps {
		if steps[i].ExternalProviders == nil {
			steps[i].ExternalProviders = make(map[string]resource.ExternalProvider)
		}
		steps[i].ExternalProviders["aws"] = awsExternalProvider()["aws"]
	}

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
		CheckDestroy:           testAccCheckAWSOrgVPCPeeringResourceDestroy,
		Steps:                  steps,
	})
}

func testAccAWSOrgVPCPeeringConnectionConfig(t *testing.T, orgName, awsRegion, serviceName, vpcName string) string {
	t.Helper()

	organizationVPC := map[string]any{
		"resource_name":   "example",
		"organization_id": template.Reference("data.aiven_organization.foo.id"),
		"cloud_name":      fmt.Sprintf("aws-%s", awsRegion),
		"network_cidr":    "10.0.0.0/24",
	}
	if vpcName != "" {
		organizationVPC["organization_vpc_name"] = vpcName
	}

	return template.InitializeTemplateStore(t).NewBuilder().
		AddDataSource("aiven_organization", map[string]any{
			"resource_name": "foo",
			"name":          orgName,
		}).
		AddResource("aws_vpc", map[string]any{
			"resource_name": "example",
			"cidr_block":    "172.16.0.0/16",
			"vpc_name":      fmt.Sprintf("%s-vpc", serviceName),
		}).
		AddResource("aws_route_table", map[string]any{
			"resource_name":    "example",
			"vpc_id":           "aws_vpc.example.id",
			"route_table_name": fmt.Sprintf("%s-route-table", serviceName),
		}).
		AddResource(organizationVPCResource, organizationVPC).
		AddResource(awsOrgVPCPeeringResource, map[string]any{
			"resource_name":       "test_peering",
			"organization_id":     template.Reference("data.aiven_organization.foo.id"),
			"organization_vpc_id": template.Reference("aiven_organization_vpc.example.organization_vpc_id"),
			"aws_account_id":      template.Reference("aws_vpc.example.owner_id"),
			"aws_vpc_id":          template.Reference("aws_vpc.example.id"),
			"aws_vpc_region":      awsRegion,
		}).
		AddDataSource(awsOrgVPCPeeringResource, map[string]any{
			"resource_name":       "test_peering",
			"organization_id":     template.Reference("aiven_aws_org_vpc_peering_connection.test_peering.organization_id"),
			"organization_vpc_id": template.Reference("aiven_aws_org_vpc_peering_connection.test_peering.organization_vpc_id"),
			"aws_account_id":      template.Reference("aiven_aws_org_vpc_peering_connection.test_peering.aws_account_id"),
			"aws_vpc_id":          template.Reference("aiven_aws_org_vpc_peering_connection.test_peering.aws_vpc_id"),
			"aws_vpc_region":      template.Reference("aiven_aws_org_vpc_peering_connection.test_peering.aws_vpc_region"),
		}).
		AddResource("aws_vpc_peering_accepter", map[string]any{
			"resource_name":         "example",
			"peering_connection_id": "aiven_aws_org_vpc_peering_connection.test_peering.aws_vpc_peering_connection_id",
			"peering_name":          fmt.Sprintf("%s-peering-accepter", serviceName),
		}).
		AddResource("aws_route", map[string]any{
			"resource_name":         "aiven_vpc_route",
			"route_table_id":        "aws_route_table.example.id",
			"destination_cidr":      "aiven_organization_vpc.example.network_cidr",
			"peering_connection_id": "aws_vpc_peering_connection_accepter.example.vpc_peering_connection_id",
		}).MustRender(t)
}

func awsExternalProvider() map[string]resource.ExternalProvider {
	return map[string]resource.ExternalProvider{
		"aws": {
			Source:            "hashicorp/aws",
			VersionConstraint: "=5.84.0",
		},
	}
}

func requireAWSConfig(t *testing.T) string {
	t.Helper()

	if os.Getenv("AWS_PROFILE") == "" {
		acc.RequireEnvVars(t, "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY")
	}

	return acc.RequireEnvVars(t, "AWS_DEFAULT_REGION")["AWS_DEFAULT_REGION"]
}

func testAccCheckAWSOrgVPCPeeringResourceDestroy(s *terraform.State) error {
	ctx := context.Background()

	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return fmt.Errorf("error initializing Aiven client: %w", err)
	}

	for _, rs := range s.RootModule().Resources {
		if rs.Type != awsOrgVPCPeeringResource {
			continue
		}

		orgID, orgVpcID, awsAccountID, awsVpcID, awsRegion, err := schemautil.SplitResourceID5(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error splitting resource with ID: %q - %w", rs.Primary.ID, err)
		}

		orgVPC, err := c.OrganizationVpcGet(ctx, orgID, orgVpcID)
		if common.IsCritical(err) {
			return fmt.Errorf("error fetching VPC (%q): %w", orgVpcID, err)
		}

		if orgVPC == nil {
			return nil // Peering connection was deleted with the VPC
		}

		var pc *organizationvpc.OrganizationVpcGetPeeringConnectionOut
		for i := range orgVPC.PeeringConnections {
			pCon := &orgVPC.PeeringConnections[i]
			if pCon.PeerCloudAccount == awsAccountID &&
				pCon.PeerVpc == awsVpcID &&
				pCon.PeerRegion != nil &&
				*pCon.PeerRegion == awsRegion {
				pc = pCon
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
