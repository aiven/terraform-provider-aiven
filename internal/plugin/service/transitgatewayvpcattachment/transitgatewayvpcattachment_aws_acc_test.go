package transitgatewayvpcattachment_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/vpc"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/mock"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	pluginvpc "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc"
)

const (
	awsTransitGatewayTestEnv = "AWS_TRANSIT_GATEWAY_TEST"
	aivenAWSAccountID        = "675999398324"
	defaultAWSRegion         = "eu-west-3"
	testPeerNetworkCIDR      = "10.0.0.0/24"
)

type awsConfig struct {
	Project string
	Region  string
}

// Run the create/import/delete cycle with Terraform and a mocked API.
func TestAttachmentIdentity(t *testing.T) {
	check := func(t *testing.T, region *string) {
		t.Helper()
		const (
			testProject          = "example-project"
			testPeerCloudAccount = "123456789012"
			testPeerVpc          = "tgw-0123456789abcdef0"
			testPeerRegion       = "eu-west-3"
		)
		const vpcID = "12345678-1234-4234-8234-123456789012"
		const address = "aiven_transit_gateway_vpc_attachment.example"
		regionConfig := ""
		regionCheck := knownvalue.Check(knownvalue.Null())
		if region != nil {
			regionConfig = fmt.Sprintf("peer_region = %q", *region)
			regionCheck = knownvalue.StringExact(*region)
		}
		config := fmt.Sprintf(`
resource "aiven_transit_gateway_vpc_attachment" "example" {
  vpc_id             = "example-project/%s"
  peer_cloud_account = "123456789012"
  peer_vpc           = "tgw-0123456789abcdef0"
  %s

  timeouts {
    create = "10m"
  }
}`, vpcID, regionConfig)
		client := avngen.NewMockClient(t)
		var mu sync.Mutex
		var exists bool
		client.EXPECT().VpcGet(mock.Anything, testProject, vpcID).RunAndReturn(func(context.Context, string, string) (*vpc.VpcGetOut, error) {
			mu.Lock()
			defer mu.Unlock()
			out := &vpc.VpcGetOut{CloudName: "aws-" + testPeerRegion}
			if exists {
				out.PeeringConnections = []vpc.PeeringConnectionOut{{
					PeerCloudAccount: testPeerCloudAccount, PeerVpc: testPeerVpc, PeerRegion: new(testPeerRegion),
					State: vpc.VpcPeeringConnectionStateTypeActive, VpcPeeringConnectionType: vpc.VpcPeeringConnectionTypeAWSTgwVpcAttachment,
				}}
			}
			return out, nil
		})
		client.EXPECT().VpcPeeringConnectionCreate(mock.Anything, testProject, vpcID, mock.Anything).
			RunAndReturn(func(context.Context, string, string, *vpc.VpcPeeringConnectionCreateIn) (*vpc.VpcPeeringConnectionCreateOut, error) {
				mu.Lock()
				defer mu.Unlock()
				exists = true
				return &vpc.VpcPeeringConnectionCreateOut{}, nil
			}).Once()
		client.EXPECT().VpcPeeringConnectionWithRegionDelete(mock.Anything, testProject, vpcID, testPeerCloudAccount, testPeerVpc, testPeerRegion).
			RunAndReturn(func(context.Context, string, string, string, string, string) (*vpc.VpcPeeringConnectionWithRegionDeleteOut, error) {
				mu.Lock()
				defer mu.Unlock()
				exists = false
				return &vpc.VpcPeeringConnectionWithRegionDeleteOut{}, nil
			}).Once()
		var importIgnore []string
		if region != nil && *region == "" {
			// A string ID omits the empty region, so string import cannot recover it.
			importIgnore = []string{"peer_region"}
		}
		var identityImport acc.IdentityImportVersionCheck
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
				"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
			},
			TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
			Steps: []resource.TestStep{
				{Config: config},
				{
					Config: config, SkipFunc: identityImport.Skip,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
					ConfigStateChecks: []statecheck.StateCheck{statecheck.ExpectIdentity(address, map[string]knownvalue.Check{
						"project": knownvalue.StringExact(testProject), "project_vpc_id": knownvalue.StringExact(vpcID),
						"peer_cloud_account": knownvalue.StringExact(testPeerCloudAccount), "peer_vpc": knownvalue.StringExact(testPeerVpc),
						"peer_region": regionCheck,
					})},
				},
				{ResourceName: address, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: importIgnore},
				{
					ResourceName: address, ImportState: true,
					ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
					// Import reads the API; configured timeouts are added locally by the plan.
					ExpectNonEmptyPlan: true,
					ImportPlanChecks: resource.ImportPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
						acc.ExpectOnlyAttributesChanged(address, "timeouts"),
					}},
				},
				{Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			},
		})
	}
	t.Run("omitted region", func(t *testing.T) { check(t, nil) })
	t.Run("explicit region", func(t *testing.T) { check(t, new(defaultAWSRegion)) })
	t.Run("empty region", func(t *testing.T) { check(t, new("")) })
}

func TestAccAivenAWSTransitGatewayVPCAttachment_basic(t *testing.T) {
	config := getAWSConfig(t)
	prefix := "test-tf-acc-" + acctest.RandString(7)
	peerRegion := config.Region
	cidrs := []string{testPeerNetworkCIDR}
	emptyCIDRs := []string{}
	ctx := t.Context()
	legacyConfig := testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, &cidrs, &peerRegion)
	separateFieldsConfig := strings.Replace(legacyConfig,
		"vpc_id             = aiven_project_vpc.aiven_vpc.id",
		"project = aiven_project_vpc.aiven_vpc.project\n  project_vpc_id = aiven_project_vpc.aiven_vpc.project_vpc_id", 1)
	if separateFieldsConfig == legacyConfig {
		t.Fatal("test configuration must replace vpc_id with separate VPC fields")
	}

	var identityImport acc.IdentityImportVersionCheck
	testCase := resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"aws": awsExternalProvider(),
		},
		Steps: []resource.TestStep{
			{
				// A null Optional+Computed value is Terraform's unconfigured case:
				// fresh Plugin Framework creates must not inherit the SDKv2 required-set behavior.
				Config: testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, nil, &peerRegion),
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, nil, 5),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
					testAccCheckAivenAWSTransitGatewayVPCAttachmentActive(ctx, config.Region),
				),
			},
			{
				Config: legacyConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, cidrs, 5),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
				),
			},
			{
				ResourceName:      transitGatewayAttachmentResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName: transitGatewayAttachmentResourceName, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
				ExpectNonEmptyPlan: true, // Configured timeouts cannot be read from the API.
				ImportPlanChecks: resource.ImportPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate),
					acc.ExpectOnlyAttributesChanged(transitGatewayAttachmentResourceName, "timeouts"),
				}},
			},
			{
				Config: separateFieldsConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, cidrs, 5),
					resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "project", "aiven_project_vpc.aiven_vpc", "project"),
					resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "project_vpc_id", "aiven_project_vpc.aiven_vpc", "project_vpc_id"),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
				),
			},
			{
				// Omitting an Optional+Computed set relinquishes management; it must
				// not silently clear the CIDRs learned during the previous step.
				Config: testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, nil, &peerRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, cidrs, 5),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
				),
			},
			{
				Config: testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, &emptyCIDRs, &peerRegion),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, emptyCIDRs, 5),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
				),
			},
			{
				// Only the timeouts change, the rest of the state stays.
				Config: strings.Replace(
					testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, &emptyCIDRs, &peerRegion),
					`create = "10m"`,
					"create = \"10m\"\n    update = \"20m\"",
					1,
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate),
						acc.ExpectOnlyAttributesChanged(transitGatewayAttachmentResourceName, "timeouts"),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, emptyCIDRs, 5),
					resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
				),
			},
			{
				// Delete the attachment while its Aiven VPC and AWS Transit Gateway
				// still exist, so their teardown cannot mask a broken Delete path.
				Config: testAccAivenAWSTransitGatewayVPCAttachmentFixture(prefix, config),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionDestroy),
					},
				},
				Check: testAccCheckAivenAWSTransitGatewayVPCAttachmentDeleted(ctx, "aws_ec2_transit_gateway.transit_gateway"),
			},
		},
	}
	// The explicit region is supported by both providers; the SDK's omitted-region
	// replacement bug is exercised separately by backwardCompat.
	for i := range testCase.Steps {
		testCase.Steps[i].ProtoV6ProviderFactories = acc.TestProtoV6ProviderFactories
		testCase.Steps[i].ExternalProviders = testCase.ExternalProviders
	}
	testCase.ProtoV6ProviderFactories = nil
	testCase.ExternalProviders = nil
	current := testCase.Steps[1]
	published := current
	published.ProtoV6ProviderFactories = nil
	published.ExternalProviders = map[string]resource.ExternalProvider{
		"aiven": acc.ExternalAivenProvider(t, "4.65.1"),
		"aws":   awsExternalProvider(),
	}
	testCase.Steps = slices.Concat(
		testCase.Steps[:2],
		acc.ProviderRollbackSteps(t, published, current, &identityImport),
		testCase.Steps[2:],
	)
	resource.Test(t, testCase)
}

func TestAccAivenAWSTransitGatewayVPCAttachment_backwardCompat(t *testing.T) {
	config := getAWSConfig(t)
	prefix := "test-tf-acc-" + acctest.RandString(7)
	cidrs := []string{testPeerNetworkCIDR}
	ctx := t.Context()
	tfConfig := testAccAivenAWSTransitGatewayVPCAttachment(prefix, config, &cidrs, nil)
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		TFConfig:           tfConfig,
		OldProviderVersion: "4.61.0",
		Checks:             testAccAivenAWSTransitGatewayVPCAttachmentChecks(config, cidrs, 4),
	})
	// The SDKv2 provider creates a four-part ID when peer_region is omitted, but
	// its Read writes the API-discovered region into the Optional-only ForceNew
	// attribute. Its post-apply plan therefore contains a known replacement.
	// The Plugin Framework provider must absorb that legacy state without a diff.
	steps[0].ExpectNonEmptyPlan = true
	steps[0].Check = resource.ComposeTestCheckFunc(
		steps[0].Check,
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", config.Region),
		testAccCheckAivenAWSTransitGatewayVPCAttachmentActive(ctx, config.Region),
	)
	steps[1].ConfigPlanChecks.PreApply = append(
		steps[1].ConfigPlanChecks.PreApply,
		plancheck.ExpectEmptyPlan(),
	)
	steps[1].Check = resource.ComposeTestCheckFunc(
		steps[1].Check,
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "peer_region"),
	)

	// The shared compatibility helper configures the old and current Aiven
	// providers. This fixture also creates and shares an AWS Transit Gateway, so
	// make the external AWS provider available in both steps.
	for i := range steps {
		if steps[i].ExternalProviders == nil {
			steps[i].ExternalProviders = make(map[string]resource.ExternalProvider)
		}
		steps[i].ExternalProviders["aws"] = awsExternalProvider()
	}
	var identityImport acc.IdentityImportVersionCheck
	steps = append(steps,
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ExternalProviders: map[string]resource.ExternalProvider{
				"aws": awsExternalProvider(),
			},
			ResourceName:      transitGatewayAttachmentResourceName,
			ImportState:       true,
			ImportStateVerify: true,
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ExternalProviders:        map[string]resource.ExternalProvider{"aws": awsExternalProvider()},
			ResourceName:             transitGatewayAttachmentResourceName, ImportState: true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			ExpectNonEmptyPlan: true, // Configured timeouts cannot be read from the API.
			ImportPlanChecks: resource.ImportPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate),
				acc.ExpectOnlyAttributesChanged(transitGatewayAttachmentResourceName, "timeouts"),
			}},
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ExternalProviders: map[string]resource.ExternalProvider{
				"aws": awsExternalProvider(),
			},
			Config: testAccAivenAWSTransitGatewayVPCAttachmentFixture(prefix, config),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionDestroy),
				},
			},
			Check: testAccCheckAivenAWSTransitGatewayVPCAttachmentDeleted(ctx, "aws_ec2_transit_gateway.transit_gateway"),
		},
	)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:               func() { acc.TestAccPreCheck(t) },
		Steps:                  steps,
	})
}

func TestAccAivenAWSTransitGatewayVPCAttachment_legacyVPCPeering(t *testing.T) {
	// The resource also accepts an ordinary AWS vpc-* and exposes its pcx-* ID.
	c := getAWSConfig(t)
	prefix := "test-tf-acc-" + acctest.RandString(7)
	config := testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeering(prefix, c)
	updatedConfig := strings.Replace(config, `create = "10m"`, "create = \"10m\"\n    update = \"20m\"", 1)
	fixture := testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeeringFixture(prefix, c)
	var id *pluginvpc.ProjectPeeringID
	var cloudID string
	checkPending := resource.ComposeTestCheckFunc(
		testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeeringChecks(c),
		resource.TestCheckResourceAttrSet(transitGatewayAttachmentResourceName, "project"),
		resource.TestCheckResourceAttrSet(transitGatewayAttachmentResourceName, "project_vpc_id"),
		func(state *terraform.State) error {
			r := state.RootModule().Resources[transitGatewayAttachmentResourceName].Primary
			cloudID = r.Attributes["peering_connection_id"]
			var err error
			id, err = pluginvpc.ParseProjectPeeringID(r.ID)
			return err
		},
	)
	deleteStep := resource.TestStep{
		Config: fixture,
		ConfigPlanChecks: resource.ConfigPlanChecks{
			PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionDestroy),
			},
		},
		Check: testAccCheckAivenAWSTransitGatewayVPCAttachmentDeleted(t.Context(), "aws_vpc.peer"),
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheckAWSPeeringCLI(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders:        map[string]resource.ExternalProvider{"aws": awsExternalProvider()},
		AdditionalCLIOptions: &resource.AdditionalCLIOptions{
			Plan: resource.PlanOptions{NoRefresh: true},
		},
		Steps: []resource.TestStep{
			{Config: config, Check: checkPending},
			{
				ResourceName:      transitGatewayAttachmentResourceName,
				ImportState:       true,
				ImportStateVerify: true,
			},
			deleteStep,
			{
				// Cover deletion while pending, then reuse the VPCs for the rejected-connection update.
				Config: config,
				Check:  checkPending,
			},
			{
				// Only the timeout changes: the update neither sends nor reads anything.
				PreConfig: func() { rejectAWSPeering(t, id, cloudID) },
				Config:    updatedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply:            []plancheck.PlanCheck{plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate)},
					PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: func(state *terraform.State) error {
					return resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "id", id.String()),
						resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "state", "PENDING_PEER"),
						resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id", cloudID),
					)(state)
				},
			},
			{
				RefreshState: true,
				Check: func(state *terraform.State) error {
					return resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "id", id.String()),
						resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "state", "REJECTED_BY_PEER"),
						resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id"),
						resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "state_info.aws_vpc_peering_connection_id"),
					)(state)
				},
			},
			deleteStep,
		},
	})
}

func TestAccAivenAWSTransitGatewayVPCAttachment_backwardCompatWithoutRefreshRejected(t *testing.T) {
	c := getAWSConfig(t)
	prefix := "test-tf-acc-" + acctest.RandString(7)
	var id *pluginvpc.ProjectPeeringID
	var cloudID string
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		// This is an ordinary AWS vpc-* peering managed through the TGW resource.
		TFConfig: testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeering(prefix, c), OldProviderVersion: "4.61.0",
	})
	steps[0].Check = resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "state", "PENDING_PEER"),
		resource.TestMatchResourceAttr(transitGatewayAttachmentResourceName, "peer_vpc", regexp.MustCompile(`^vpc-`)),
		resource.TestMatchResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id", regexp.MustCompile(`^pcx-`)),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "peering_connection_id", transitGatewayAttachmentResourceName, "state_info.aws_vpc_peering_connection_id"),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "project"),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "project_vpc_id"),
		func(state *terraform.State) error {
			r := state.RootModule().Resources[transitGatewayAttachmentResourceName].Primary
			cloudID = r.Attributes["peering_connection_id"]
			var err error
			id, err = pluginvpc.ParseProjectPeeringID(r.ID)
			return err
		},
	)
	steps[1].PreConfig = func() {
		// Leave the old Terraform state untouched while the peer rejects the request.
		rejectAWSPeering(t, id, cloudID)
	}
	steps[1].ConfigPlanChecks = resource.ConfigPlanChecks{
		PreApply:            []plancheck.PlanCheck{plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate)},
		PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	steps[1].Check = func(state *terraform.State) error {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "id", id.String()),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "project", id.Project),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "project_vpc_id", id.ProjectVPCID),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "state", "REJECTED_BY_PEER"),
			resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id"),
			resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "state_info.aws_vpc_peering_connection_id"),
		)(state)
	}
	for i := range steps {
		if steps[i].ExternalProviders == nil {
			steps[i].ExternalProviders = make(map[string]resource.ExternalProvider)
		}
		steps[i].ExternalProviders["aws"] = awsExternalProvider()
	}
	resource.Test(t, resource.TestCase{
		PreCheck: func() { preCheckAWSPeeringCLI(t) },
		AdditionalCLIOptions: &resource.AdditionalCLIOptions{
			Plan: resource.PlanOptions{NoRefresh: true},
		},
		Steps: steps,
	})
}

func TestAccAivenAWSTransitGatewayVPCAttachment_backwardCompatWithoutRefreshUnconfiguredCIDRs(t *testing.T) {
	c := getAWSConfig(t)
	prefix := "test-tf-acc-" + acctest.RandString(7)
	cidrs := []string{testPeerNetworkCIDR}
	const migratedCIDR = "10.20.0.0/24"
	const updatedCIDR = "10.30.0.0/24"
	var id *pluginvpc.ProjectPeeringID
	config := testAccAivenAWSTransitGatewayVPCAttachment(prefix, c, nil, &c.Region)
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		TFConfig: config,
		// This PF version permits omitted CIDRs but predates the separate VPC fields.
		OldProviderVersion: "4.65.0",
	})
	for i := range steps {
		if steps[i].ExternalProviders == nil {
			steps[i].ExternalProviders = make(map[string]resource.ExternalProvider)
		}
		steps[i].ExternalProviders["aws"] = awsExternalProvider()
	}
	create := steps[0]
	create.Config = testAccAivenAWSTransitGatewayVPCAttachment(prefix, c, &cidrs, &c.Region)
	create.Check = resource.ComposeTestCheckFunc(
		testAccAivenAWSTransitGatewayVPCAttachmentChecks(c, cidrs, 5),
		testAccCheckAivenAWSTransitGatewayVPCAttachmentActive(t.Context(), c.Region),
		func(state *terraform.State) error {
			var err error
			id, err = pluginvpc.ParseProjectPeeringID(state.RootModule().Resources[transitGatewayAttachmentResourceName].Primary.ID)
			return err
		},
	)
	// Stop configuring CIDRs under the old provider, retaining the learned set in state.
	steps[0].ConfigPlanChecks.PreApply = []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}
	steps[0].Check = resource.ComposeTestCheckFunc(
		testAccAivenAWSTransitGatewayVPCAttachmentChecks(c, cidrs, 5),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "project"),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "project_vpc_id"),
	)
	steps[1].PreConfig = func() {
		// Change only the API; the no-refresh upgrade must not restore the old CIDRs.
		replaceAWSTransitGatewayCIDR(t, id, testPeerNetworkCIDR, migratedCIDR)
	}
	steps[1].ConfigPlanChecks = resource.ConfigPlanChecks{
		PreApply:            []plancheck.PlanCheck{plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate)},
		PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}
	steps[1].Check = func(state *terraform.State) error {
		return resource.ComposeTestCheckFunc(
			testAccAivenAWSTransitGatewayVPCAttachmentChecks(c, []string{migratedCIDR}, 5),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "id", id.String()),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "project", id.Project),
			resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "project_vpc_id", id.ProjectVPCID),
		)(state)
	}
	steps = append([]resource.TestStep{create}, steps...)
	steps = append(
		steps,
		resource.TestStep{
			// A later timeout-only update must also leave unconfigured CIDRs alone. It doesn't read them back.
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ExternalProviders:        map[string]resource.ExternalProvider{"aws": awsExternalProvider()},
			PreConfig:                func() { replaceAWSTransitGatewayCIDR(t, id, migratedCIDR, updatedCIDR) },
			Config:                   strings.Replace(config, `create = "10m"`, "create = \"10m\"\n    update = \"20m\"", 1),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply:            []plancheck.PlanCheck{plancheck.ExpectResourceAction(transitGatewayAttachmentResourceName, plancheck.ResourceActionUpdate)},
				PostApplyPreRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			Check: resource.TestCheckTypeSetElemAttr(transitGatewayAttachmentResourceName, "user_peer_network_cidrs.*", migratedCIDR),
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ExternalProviders:        map[string]resource.ExternalProvider{"aws": awsExternalProvider()},
			RefreshState:             true,
			Check:                    testAccAivenAWSTransitGatewayVPCAttachmentChecks(c, []string{updatedCIDR}, 5),
		},
	)
	resource.Test(t, resource.TestCase{
		PreCheck: func() { acc.TestAccPreCheck(t) },
		AdditionalCLIOptions: &resource.AdditionalCLIOptions{
			Plan: resource.PlanOptions{NoRefresh: true},
		},
		Steps: steps,
	})
}

func testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeeringChecks(c *awsConfig) resource.TestCheckFunc {
	peeringIDPattern := regexp.MustCompile(`^pcx-[[:xdigit:]]+$`)

	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "vpc_id", "aiven_project_vpc.aiven_vpc", "id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "peer_cloud_account", "aws_vpc.peer", "owner_id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "peer_vpc", "aws_vpc.peer", "id"),
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "peer_region", c.Region),
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "state", string(vpc.VpcPeeringConnectionStateTypePendingPeer)),
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "user_peer_network_cidrs.#", "0"),
		resource.TestMatchResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id", peeringIDPattern),
		resource.TestCheckResourceAttrPair(
			transitGatewayAttachmentResourceName,
			"peering_connection_id",
			transitGatewayAttachmentResourceName,
			"state_info.aws_vpc_peering_connection_id",
		),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "state_info.aws_transit_gateway_attachment_id"),
		testAccCheckAivenTransitGatewayVPCAttachmentIDParts(5),

		// Data source
		testAccCheckAivenAWSTransitGatewayVPCAttachmentDataSourceID(c.Region),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "vpc_id", transitGatewayAttachmentResourceName, "vpc_id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "peer_cloud_account", transitGatewayAttachmentResourceName, "peer_cloud_account"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "peer_vpc", transitGatewayAttachmentResourceName, "peer_vpc"),
		resource.TestCheckResourceAttr(transitGatewayAttachmentDataSourceName, "peer_region", c.Region),
		resource.TestCheckResourceAttr(transitGatewayAttachmentDataSourceName, "state", string(vpc.VpcPeeringConnectionStateTypePendingPeer)),
		resource.TestCheckResourceAttr(transitGatewayAttachmentDataSourceName, "user_peer_network_cidrs.#", "0"),
		resource.TestMatchResourceAttr(transitGatewayAttachmentDataSourceName, "peering_connection_id", peeringIDPattern),
		resource.TestCheckResourceAttrPair(
			transitGatewayAttachmentDataSourceName,
			"peering_connection_id",
			transitGatewayAttachmentDataSourceName,
			"state_info.aws_vpc_peering_connection_id",
		),
		resource.TestCheckResourceAttrPair(
			transitGatewayAttachmentDataSourceName,
			"peering_connection_id",
			transitGatewayAttachmentResourceName,
			"peering_connection_id",
		),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentDataSourceName, "state_info.aws_transit_gateway_attachment_id"),
	)
}

func testAccAivenAWSTransitGatewayVPCAttachmentChecks(c *awsConfig, cidrs []string, idParts int) resource.TestCheckFunc {
	checks := make([]resource.TestCheckFunc, 0, 17+2*len(cidrs))
	checks = append(checks,
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "vpc_id", "aiven_project_vpc.aiven_vpc", "id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "peer_cloud_account", "aws_ec2_transit_gateway.transit_gateway", "owner_id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentResourceName, "peer_vpc", "aws_ec2_transit_gateway.transit_gateway", "id"),
		resource.TestCheckResourceAttr(transitGatewayAttachmentResourceName, "user_peer_network_cidrs.#", strconv.Itoa(len(cidrs))),
		resource.TestMatchResourceAttr(transitGatewayAttachmentResourceName, "state", liveAttachmentStatePattern),
		resource.TestCheckResourceAttrSet(transitGatewayAttachmentResourceName, "state_info.aws_transit_gateway_attachment_id"),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentResourceName, "peering_connection_id"),
		testAccCheckAivenTransitGatewayVPCAttachmentIDParts(idParts),

		testAccCheckAivenAWSTransitGatewayVPCAttachmentDataSourceID(c.Region),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "vpc_id", transitGatewayAttachmentResourceName, "vpc_id"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "peer_cloud_account", transitGatewayAttachmentResourceName, "peer_cloud_account"),
		resource.TestCheckResourceAttrPair(transitGatewayAttachmentDataSourceName, "peer_vpc", transitGatewayAttachmentResourceName, "peer_vpc"),
		resource.TestCheckResourceAttr(transitGatewayAttachmentDataSourceName, "peer_region", c.Region),
		resource.TestMatchResourceAttr(transitGatewayAttachmentDataSourceName, "state", liveAttachmentStatePattern),
		resource.TestCheckResourceAttrPair(
			transitGatewayAttachmentDataSourceName,
			"state_info.aws_transit_gateway_attachment_id",
			transitGatewayAttachmentResourceName,
			"state_info.aws_transit_gateway_attachment_id",
		),
		resource.TestCheckNoResourceAttr(transitGatewayAttachmentDataSourceName, "peering_connection_id"),
		resource.TestCheckResourceAttr(transitGatewayAttachmentDataSourceName, "user_peer_network_cidrs.#", strconv.Itoa(len(cidrs))),
	)
	for _, cidr := range cidrs {
		checks = append(checks,
			resource.TestCheckTypeSetElemAttr(transitGatewayAttachmentResourceName, "user_peer_network_cidrs.*", cidr),
			resource.TestCheckTypeSetElemAttr(transitGatewayAttachmentDataSourceName, "user_peer_network_cidrs.*", cidr),
		)
	}

	return resource.ComposeTestCheckFunc(checks...)
}

func testAccCheckAivenAWSTransitGatewayVPCAttachmentDataSourceID(peerRegion string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attachment, ok := s.RootModule().Resources[transitGatewayAttachmentResourceName]
		if !ok {
			return fmt.Errorf("transit gateway VPC attachment not found in state")
		}
		dataSource, ok := s.RootModule().Resources[transitGatewayAttachmentDataSourceName]
		if !ok {
			return fmt.Errorf("transit gateway VPC attachment data source not found in state")
		}

		want := attachment.Primary.ID
		switch len(strings.Split(want, "/")) {
		case 4:
			want += "/" + peerRegion
		case 5:
		default:
			return fmt.Errorf("expected resource ID with 4-5 parts, got %q", attachment.Primary.ID)
		}
		if got := dataSource.Primary.ID; got != want {
			return fmt.Errorf(
				"expected transit gateway VPC attachment data source ID %q, got %q",
				want,
				got,
			)
		}
		return nil
	}
}

func testAccCheckAivenAWSTransitGatewayVPCAttachmentActive(ctx context.Context, peerRegion string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attachment, ok := s.RootModule().Resources[transitGatewayAttachmentResourceName]
		if !ok {
			return fmt.Errorf("transit gateway VPC attachment not found in state")
		}

		parts := strings.Split(attachment.Primary.ID, "/")
		if len(parts) != 4 && len(parts) != 5 {
			return fmt.Errorf("parse transit gateway VPC attachment ID: expected 4-5 parts, got %d", len(parts))
		}
		project, projectVPCID, peerCloudAccount, peerVPC := parts[0], parts[1], parts[2], parts[3]
		if len(parts) == 5 && parts[4] != peerRegion {
			return fmt.Errorf("expected peer region %q in transit gateway VPC attachment ID, got %q", peerRegion, parts[4])
		}

		client, err := acc.GetTestGenAivenClient()
		if err != nil {
			return fmt.Errorf("initialize Aiven client: %w", err)
		}
		wait := &retry.StateChangeConf{
			Pending: []string{
				string(vpc.VpcPeeringConnectionStateTypeApproved),
				string(vpc.VpcPeeringConnectionStateTypeApprovedPeerRequested),
				string(vpc.VpcPeeringConnectionStateTypePendingPeer),
			},
			Target: []string{string(vpc.VpcPeeringConnectionStateTypeActive)},
			Refresh: func() (any, string, error) {
				vpcOut, err := client.VpcGet(ctx, project, projectVPCID)
				if err != nil {
					return nil, "", fmt.Errorf("get Aiven project VPC: %w", err)
				}

				for _, connection := range vpcOut.PeeringConnections {
					if connection.PeerCloudAccount != peerCloudAccount || connection.PeerVpc != peerVPC {
						continue
					}
					if connection.PeerRegion == nil || *connection.PeerRegion != peerRegion {
						continue
					}
					if connection.VpcPeeringConnectionType != vpc.VpcPeeringConnectionTypeAWSTgwVpcAttachment {
						return nil, "", fmt.Errorf("expected %q peering connection type, got %q", vpc.VpcPeeringConnectionTypeAWSTgwVpcAttachment, connection.VpcPeeringConnectionType)
					}

					return &connection, string(connection.State), nil
				}

				return nil, "", fmt.Errorf("transit gateway VPC attachment %q not found in Aiven VPC", attachment.Primary.ID)
			},
			Timeout:      10 * time.Minute,
			PollInterval: 5 * time.Second,
		}
		if _, err := wait.WaitForStateContext(ctx); err != nil {
			return fmt.Errorf("wait for active transit gateway VPC attachment: %w", err)
		}

		return nil
	}
}

func testAccCheckAivenAWSTransitGatewayVPCAttachmentDeleted(ctx context.Context, peerResourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		projectVPC, ok := s.RootModule().Resources["aiven_project_vpc.aiven_vpc"]
		if !ok {
			return fmt.Errorf("Aiven project VPC not found in state")
		}
		peer, ok := s.RootModule().Resources[peerResourceName]
		if !ok {
			return fmt.Errorf("peer AWS resource %q not found in state", peerResourceName)
		}

		parts := strings.Split(projectVPC.Primary.ID, "/")
		if len(parts) != 2 {
			return fmt.Errorf("parse Aiven project VPC ID: expected 2 parts, got %d", len(parts))
		}

		client, err := acc.GetTestGenAivenClient()
		if err != nil {
			return fmt.Errorf("initialize Aiven client: %w", err)
		}
		vpcOut, err := client.VpcGet(ctx, parts[0], parts[1])
		if err != nil {
			return fmt.Errorf("get Aiven project VPC: %w", err)
		}

		peerCloudAccount := peer.Primary.Attributes["owner_id"]
		for _, connection := range vpcOut.PeeringConnections {
			if connection.PeerCloudAccount == peerCloudAccount && connection.PeerVpc == peer.Primary.ID {
				return fmt.Errorf("VPC peering connection for AWS resource %q still exists in state %q", peer.Primary.ID, connection.State)
			}
		}

		return nil
	}
}

func testAccAivenAWSTransitGatewayVPCAttachment(prefix string, c *awsConfig, cidrs *[]string, peerRegion *string) string {
	peerRegionValue := "null"
	if peerRegion != nil {
		peerRegionValue = strconv.Quote(*peerRegion)
	}
	cidrsValue := "null"
	if cidrs != nil {
		cidrsValue = formatCIDRs(*cidrs)
	}

	return testAccAivenAWSTransitGatewayVPCAttachmentFixture(prefix, c) + fmt.Sprintf(`
resource "aiven_transit_gateway_vpc_attachment" "attachment" {
  vpc_id             = aiven_project_vpc.aiven_vpc.id
  peer_cloud_account = aws_ec2_transit_gateway.transit_gateway.owner_id
  peer_region        = %[1]s
  peer_vpc           = aws_ec2_transit_gateway.transit_gateway.id

  user_peer_network_cidrs = %[2]s

  depends_on = [
    aws_ram_resource_association.transit_gateway,
    aws_ram_principal_association.aiven,
  ]

  timeouts {
    create = "10m"
  }
}

data "aiven_transit_gateway_vpc_attachment" "attachment" {
  vpc_id             = aiven_transit_gateway_vpc_attachment.attachment.vpc_id
  peer_cloud_account = aiven_transit_gateway_vpc_attachment.attachment.peer_cloud_account
  peer_vpc           = aiven_transit_gateway_vpc_attachment.attachment.peer_vpc
}
`, peerRegionValue, cidrsValue)
}

func testAccAivenAWSTransitGatewayVPCAttachmentFixture(prefix string, c *awsConfig) string {
	return fmt.Sprintf(`
data "aiven_project" "project" {
  project = %[2]q
}

provider "aws" {
  region = %[3]q
}

resource "aiven_project_vpc" "aiven_vpc" {
  project      = data.aiven_project.project.project
  cloud_name   = "aws-%[3]s"
  network_cidr = "10.0.1.0/24"

  timeouts {
    create = "15m"
  }
}

resource "aws_ec2_transit_gateway" "transit_gateway" {
  auto_accept_shared_attachments = "enable"

  tags = {
    Name = "%[1]s-transit-gateway"
  }

  timeouts {
    delete = "20m"
  }
}

resource "aws_ram_resource_share" "transit_gateway" {
  name                      = "%[1]s-transit-gateway"
  allow_external_principals = true
}

resource "aws_ram_resource_association" "transit_gateway" {
  resource_arn       = aws_ec2_transit_gateway.transit_gateway.arn
  resource_share_arn = aws_ram_resource_share.transit_gateway.arn
}

resource "aws_ram_principal_association" "aiven" {
  principal          = %[4]q
  resource_share_arn = aws_ram_resource_share.transit_gateway.arn
}
`, prefix, c.Project, c.Region, aivenAWSAccountID)
}

func testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeering(prefix string, c *awsConfig) string {
	return testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeeringFixture(prefix, c) + fmt.Sprintf(`
resource "aiven_transit_gateway_vpc_attachment" "attachment" {
  vpc_id             = aiven_project_vpc.aiven_vpc.id
  peer_cloud_account = aws_vpc.peer.owner_id
  peer_region        = %[1]q
  peer_vpc           = aws_vpc.peer.id

  user_peer_network_cidrs = []

  timeouts {
    create = "10m"
  }
}

data "aiven_transit_gateway_vpc_attachment" "attachment" {
  vpc_id             = aiven_transit_gateway_vpc_attachment.attachment.vpc_id
  peer_cloud_account = aiven_transit_gateway_vpc_attachment.attachment.peer_cloud_account
  peer_vpc           = aiven_transit_gateway_vpc_attachment.attachment.peer_vpc
}
`, c.Region)
}

func testAccAivenAWSTransitGatewayVPCAttachmentLegacyVPCPeeringFixture(prefix string, c *awsConfig) string {
	return fmt.Sprintf(`
data "aiven_project" "project" {
  project = %[2]q
}

provider "aws" {
  region = %[3]q
}

resource "aiven_project_vpc" "aiven_vpc" {
  project      = data.aiven_project.project.project
  cloud_name   = "aws-%[3]s"
  network_cidr = "10.0.1.0/24"

  timeouts {
    create = "15m"
  }
}

resource "aws_vpc" "peer" {
  cidr_block = "10.0.0.0/24"

  tags = {
    Name = "%[1]s-legacy-vpc-peering"
  }
}
`, prefix, c.Project, c.Region)
}

func formatCIDRs(cidrs []string) string {
	if len(cidrs) == 0 {
		return "[]"
	}

	quoted := make([]string, len(cidrs))
	for i, cidr := range cidrs {
		quoted[i] = strconv.Quote(cidr)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func getAWSConfig(t *testing.T) *awsConfig {
	t.Helper()

	if os.Getenv(awsTransitGatewayTestEnv) == "" {
		t.Skipf("environment variable %s must be set to run this test", awsTransitGatewayTestEnv)
	}

	region := os.Getenv("AWS_REGION")
	if region == "" {
		region = os.Getenv("AWS_DEFAULT_REGION")
	}
	if region == "" {
		region = defaultAWSRegion
	}

	return &awsConfig{
		Project: acc.ProjectName(),
		Region:  region,
	}
}

func awsExternalProvider() resource.ExternalProvider {
	return resource.ExternalProvider{
		Source:            "hashicorp/aws",
		VersionConstraint: "=6.23.0",
	}
}

func preCheckAWSPeeringCLI(t *testing.T) {
	t.Helper()
	acc.TestAccPreCheck(t)
	if _, err := exec.LookPath("aws"); err != nil {
		t.Fatalf("AWS CLI v2 is required to reject peering outside Terraform: %v", err)
	}
}

func replaceAWSTransitGatewayCIDR(t *testing.T, id *pluginvpc.ProjectPeeringID, oldCIDR, newCIDR string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		t.Fatal(err)
	}
	add := []vpc.AddIn{{
		Cidr: newCIDR, PeerCloudAccount: id.PeerCloudAccount, PeerVpc: id.PeerVPC, PeerRegion: id.PeerRegion,
	}}
	remove := []string{oldCIDR}
	if _, err := client.VpcPeeringConnectionUpdate(ctx, id.Project, id.ProjectVPCID, &vpc.VpcPeeringConnectionUpdateIn{
		Add: &add, Delete: &remove,
	}); err != nil {
		t.Fatalf("change TGW CIDRs outside Terraform: %v", err)
	}
	wait := &retry.StateChangeConf{
		Target: []string{"updated"},
		Refresh: func() (any, string, error) {
			connection, err := id.Find(ctx, client)
			if err != nil {
				return nil, "", err
			}
			if connection.State == vpc.VpcPeeringConnectionStateTypeActive &&
				len(connection.UserPeerNetworkCidrs) == 1 && connection.UserPeerNetworkCidrs[0] == newCIDR {
				return connection, "updated", nil
			}
			return connection, string(connection.State), nil
		},
		Timeout:      10 * time.Minute,
		PollInterval: 5 * time.Second,
	}
	if _, err := wait.WaitForStateContext(ctx); err != nil {
		t.Fatalf("wait for externally changed TGW CIDRs: %v", err)
	}
}

func rejectAWSPeering(t *testing.T, id *pluginvpc.ProjectPeeringID, cloudID string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "aws", "ec2", "reject-vpc-peering-connection",
		"--vpc-peering-connection-id", cloudID, "--region", *id.PeerRegion, "--no-cli-pager", "--no-cli-auto-prompt")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("reject AWS peering connection: %v\n%s", err, output)
	}
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		t.Fatal(err)
	}
	wait := &retry.StateChangeConf{
		Target: []string{string(vpc.VpcPeeringConnectionStateTypeRejectedByPeer)},
		Refresh: func() (any, string, error) {
			connection, err := id.Find(ctx, client)
			if err != nil {
				return nil, "", err
			}
			return connection, string(connection.State), nil
		},
		Timeout:      10 * time.Minute,
		PollInterval: 5 * time.Second,
	}
	connection, err := wait.WaitForStateContext(ctx)
	if err != nil {
		t.Fatalf("wait for Aiven to report rejected peering: %v", err)
	}
	if _, ok := connection.(*vpc.PeeringConnectionOut).StateInfo["aws_vpc_peering_connection_id"]; ok {
		t.Fatal("rejected peering still has an AWS peering ID in the API")
	}
}
