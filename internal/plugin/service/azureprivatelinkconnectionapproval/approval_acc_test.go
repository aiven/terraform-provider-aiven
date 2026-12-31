package azureprivatelinkconnectionapproval_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	sdkdiag "github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

const (
	approvalAddress    = "aiven_azure_privatelink_connection_approval.test"
	privatelinkAddress = "aiven_azure_privatelink.private_link"
	endpointAddress    = "azurerm_private_endpoint.private_endpoint"

	endpointID = "/subscriptions/00000000-0000-4000-8000-000000000000/resourceGroups/rg/providers/Microsoft.Network/privateEndpoints/first"
)

var azurermProvider = resource.ExternalProvider{Source: "hashicorp/azurerm", VersionConstraint: "=3.30.0"}

func TestAccAivenAzurePrivatelinkConnectionApproval_basic(t *testing.T) {
	fixture := testAccAzurePrivatelinkFixture(t)
	var connectionID, initialIP, updatedIP string
	var identityImport acc.IdentityImportVersionCheck
	resource.ParallelTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders:        map[string]resource.ExternalProvider{"azurerm": azurermProvider},
		CheckDestroy:             checkAzurePrivatelinkDestroyed,
		Steps: []resource.TestStep{
			{
				Config: fixture + azureApproval,
				Check: resource.ComposeTestCheckFunc(
					azureApprovalChecks(),
					acc.StoreAttr(approvalAddress, "privatelink_connection_id", &connectionID),
					acc.StoreAttr(approvalAddress, "endpoint_ip_address", &initialIP),
				),
			},
			// This fixture also exercises import of the parent Private Link.
			{ResourceName: privatelinkAddress, ImportState: true, ImportStateVerify: true},
			{
				ResourceName: privatelinkAddress, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			},
			// Import before configuring the ARM ID. AzureRM and Aiven can spell it differently.
			{ResourceName: approvalAddress, ImportState: true, ImportStateVerify: true},
			{
				ResourceName: approvalAddress, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			},
			{
				Config: fixture + azureApprovalWithNewIP,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(approvalAddress, "state", "active"),
					resource.TestCheckResourceAttrPtr(approvalAddress, "privatelink_connection_id", &connectionID),
					resource.TestCheckResourceAttrPair(approvalAddress, "private_endpoint_id", endpointAddress, "id"),
					resource.TestMatchResourceAttr(approvalAddress, "endpoint_ip_address", regexp.MustCompile(`^10\.0\.2\.25[01]$`)),
					acc.CheckAttrDiffers(approvalAddress, "endpoint_ip_address", &initialIP),
					acc.StoreAttr(approvalAddress, "endpoint_ip_address", &updatedIP),
				),
			},
			{
				// Forget the approval while both ends of the connection are still present.
				Config: fixture,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionDestroy),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(privatelinkAddress, "state", "active"),
					resource.TestCheckResourceAttrSet(endpointAddress, "id"),
					func(s *terraform.State) error {
						return checkAzureApprovalRemoved(t.Context(), s, connectionID, updatedIP)
					},
				),
			},
		},
	})
}

func TestAccAivenAzurePrivatelinkConnectionApproval_backwardCompat(t *testing.T) {
	fixture := testAccAzurePrivatelinkFixture(t)
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		OldProviderVersion: "4.68.0", // Keep testing the SDKv2 upgrade after the migration ships.
		TFConfig:           fixture + azureApproval,
		Checks:             azureApprovalChecks(),
		ConfigPlanChecks:   resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
	})
	steps[0].ExternalProviders["azurerm"] = azurermProvider
	steps[1].ExternalProviders = map[string]resource.ExternalProvider{"azurerm": azurermProvider}
	resource.Test(t, resource.TestCase{
		PreCheck:     func() { acc.TestAccPreCheck(t) },
		CheckDestroy: checkAzurePrivatelinkDestroyed,
		Steps:        steps,
	})
}

func azureApprovalChecks() resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr("aiven_project_vpc.project_vpc", "state", "ACTIVE"),
		resource.TestCheckResourceAttr("aiven_grafana.grafana", "state", "RUNNING"),
		resource.TestCheckResourceAttr(privatelinkAddress, "state", "active"),
		resource.TestCheckResourceAttrPair(approvalAddress, "id", privatelinkAddress, "id"),
		resource.TestCheckResourceAttr(approvalAddress, "state", "active"),
		resource.TestCheckResourceAttrPair(approvalAddress, "endpoint_ip_address", endpointAddress, "private_service_connection.0.private_ip_address"),
		resource.TestCheckResourceAttrSet(approvalAddress, "privatelink_connection_id"),
		resource.TestCheckResourceAttrSet("azurerm_resource_group.resource_group", "id"),
		resource.TestCheckResourceAttrSet("azurerm_virtual_network.virtual_network", "id"),
		resource.TestCheckResourceAttrSet("azurerm_subnet.subnet", "id"),
		resource.TestCheckResourceAttrSet(endpointAddress, "id"),
	)
}

func checkAzureApprovalRemoved(ctx context.Context, s *terraform.State, connectionID, updatedIP string) error {
	if _, ok := s.RootModule().Resources[approvalAddress]; ok {
		return fmt.Errorf("%s remains in state after removal", approvalAddress)
	}
	link, err := acc.ResourceFromState(s, privatelinkAddress)
	if err != nil {
		return err
	}
	attrs := link.Primary.Attributes
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}
	connections, err := client.ServicePrivatelinkAzureConnectionList(ctx, attrs["project"], attrs["service_name"])
	if err != nil {
		return err
	}
	for _, c := range connections {
		if c.PrivatelinkConnectionId != connectionID {
			continue
		}
		if c.State != privatelink.ConnectionStateTypeActive {
			return fmt.Errorf("expected an active connection after removing the approval, got state %q", c.State)
		}
		if c.UserIPAddress != updatedIP {
			return fmt.Errorf("connection IP changed after removing the approval")
		}
		return nil
	}
	return fmt.Errorf("connection disappeared after removing the approval")
}

func checkAzurePrivatelinkDestroyed(s *terraform.State) error {
	link, ok := s.RootModule().Resources[privatelinkAddress]
	if !ok {
		return nil
	}
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}
	attrs := link.Primary.Attributes
	_, err = client.ServicePrivatelinkAzureGet(context.Background(), attrs["project"], attrs["service_name"])
	if err == nil {
		return fmt.Errorf("%s still exists after destroy", privatelinkAddress)
	}
	return common.OmitNotFound(err)
}

// The initial configuration also runs with SDKv2, which has no private_endpoint_id.
const azureApproval = `
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = aiven_grafana.grafana.project
  service_name        = aiven_grafana.grafana.service_name
  endpoint_ip_address = local.endpoint_ip
}
`

// Aiven accepts a different address for an active endpoint. Azure may have already assigned .250.
const azureApprovalWithNewIP = `
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = aiven_grafana.grafana.project
  service_name        = aiven_grafana.grafana.service_name
  private_endpoint_id = azurerm_private_endpoint.private_endpoint.id
  endpoint_ip_address = local.endpoint_ip == "10.0.2.250" ? "10.0.2.251" : "10.0.2.250"
}
`

func testAccAzurePrivatelinkFixture(t *testing.T) string {
	t.Helper()
	acc.SkipIfNotAcc(t)
	// AzureRM authenticates through its environment or Azure CLI. Private Link needs no peering app.
	azure := acc.RequireEnvVars(t, "AZURE_TENANT_ID", "AZURE_SUBSCRIPTION_ID")
	return fmt.Sprintf(`
provider "azurerm" {
  features {}
  tenant_id       = %[3]q
  subscription_id = %[4]q
}

resource "aiven_project_vpc" "project_vpc" {
  project      = %[2]q
  cloud_name   = "azure-germany-north"
  network_cidr = "192.168.1.0/24"

  timeouts {
    create = "15m"
  }
}

resource "aiven_static_ip" "static_ips" {
  count      = 2
  project    = aiven_project_vpc.project_vpc.project
  cloud_name = aiven_project_vpc.project_vpc.cloud_name
}

# The smallest Grafana plan in azure-germany-north is startup-4.
resource "aiven_grafana" "grafana" {
  service_name   = "%[1]s-grafana"
  project        = aiven_project_vpc.project_vpc.project
  project_vpc_id = aiven_project_vpc.project_vpc.id
  cloud_name     = aiven_project_vpc.project_vpc.cloud_name
  plan           = "startup-4" # nosemgrep: large-plan-in-test-grafana
  static_ips     = [for sip in aiven_static_ip.static_ips : sip.static_ip_address_id]

  grafana_user_config {
    static_ips = true

    privatelink_access {
      grafana = true
    }
  }
}

resource "aiven_azure_privatelink" "private_link" {
  project      = aiven_grafana.grafana.project
  service_name = aiven_grafana.grafana.service_name

  user_subscription_ids = [
    %[4]q,
  ]
}

resource "azurerm_resource_group" "resource_group" {
  location = "germanynorth"
  name     = "%[1]s-private-link"
}

resource "azurerm_virtual_network" "virtual_network" {
  name                = "%[1]s-virtual-network"
  address_space       = ["10.0.0.0/16"]
  location            = azurerm_resource_group.resource_group.location
  resource_group_name = azurerm_resource_group.resource_group.name
}

resource "azurerm_subnet" "subnet" {
  name                 = "%[1]s-subnet"
  resource_group_name  = azurerm_resource_group.resource_group.name
  virtual_network_name = azurerm_virtual_network.virtual_network.name
  address_prefixes     = ["10.0.2.0/24"]
}

resource "azurerm_private_endpoint" "private_endpoint" {
  name                = "%[1]s-private-endpoint"
  location            = azurerm_resource_group.resource_group.location
  resource_group_name = azurerm_resource_group.resource_group.name
  subnet_id           = azurerm_subnet.subnet.id

  private_service_connection {
    name                           = aiven_grafana.grafana.service_name
    request_message                = aiven_grafana.grafana.service_name
    private_connection_resource_id = aiven_azure_privatelink.private_link.azure_service_id
    is_manual_connection           = true
  }

  depends_on = [
    aiven_azure_privatelink.private_link,
  ]
}

locals {
  endpoint_ip = azurerm_private_endpoint.private_endpoint.private_service_connection[0].private_ip_address
}
`, acc.RandName("plapproval"), acc.ProjectName(), azure["AZURE_TENANT_ID"], azure["AZURE_SUBSCRIPTION_ID"])
}

// The tests below run Terraform locally with no cloud credentials or services.

func approvalConfig(ip string, attributes ...string) string {
	return approvalConfigWithAttributes(append([]string{fmt.Sprintf("endpoint_ip_address = %q", ip)}, attributes...)...)
}

func approvalConfigWithAttributes(attributes ...string) string {
	return fmt.Sprintf(`
resource "aiven_azure_privatelink_connection_approval" "test" {
  project      = "test-project"
  service_name = "test-service"
  %s
}
`, strings.Join(attributes, "\n  "))
}

func approvalCheck(ip string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(approvalAddress, "id", "test-project/test-service"),
		resource.TestCheckResourceAttr(approvalAddress, "project", "test-project"),
		resource.TestCheckResourceAttr(approvalAddress, "service_name", "test-service"),
		resource.TestCheckResourceAttr(approvalAddress, "privatelink_connection_id", "plc-one"),
		resource.TestCheckResourceAttr(approvalAddress, "state", "active"),
		resource.TestCheckResourceAttr(approvalAddress, "endpoint_ip_address", ip),
	)
}

func frameworkFactories(client avngen.Client) map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
	}
}

func TestApprovalTerraformLifecycle(t *testing.T) {
	noop := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	t.Run("approve and import without an endpoint ID", func(t *testing.T) {
		client, _ := pendingApproval(t, "10.0.2.4")
		config := approvalConfig("10.0.2.4")
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			Steps: []resource.TestStep{
				{
					Config: config,
					Check: resource.ComposeTestCheckFunc(
						approvalCheck("10.0.2.4"),
						resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", strings.ToLower(endpointID)),
					),
				},
				{Config: config, ConfigPlanChecks: noop},
				{ResourceName: approvalAddress, ImportState: true, ImportStateVerify: true},
			},
		})
	})

	t.Run("computed endpoint ID and IP", func(t *testing.T) {
		client, publish := pendingApproval(t, "10.0.2.4")
		config := func(ip string) string {
			return fmt.Sprintf(`
resource "terraform_data" "endpoint" {
  input = { id = "%s", ip = "%s" }
}
`, endpointID, ip) + approvalConfigWithAttributes(
				"private_endpoint_id = terraform_data.endpoint.output.id",
				"endpoint_ip_address = terraform_data.endpoint.output.ip",
			)
		}
		check := func(ip string) resource.TestCheckFunc {
			return resource.ComposeTestCheckFunc(
				approvalCheck(ip),
				resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", endpointID),
			)
		}
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_4_0)},
			Steps: []resource.TestStep{
				{Config: config("10.0.2.4"), Check: check("10.0.2.4")},
				{Config: config("10.0.2.4"), ConfigPlanChecks: noop},
				{
					PreConfig: func() {
						client.EXPECT().ServicePrivatelinkAzureRefresh(mock.Anything, "test-project", "test-service").Return(nil).Once()
						expectIPUpdate(client, publish, strings.ToLower(endpointID), "10.0.2.5")
					},
					Config: config("10.0.2.5"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(approvalAddress, tfjsonpath.New("privatelink_connection_id"), knownvalue.StringExact("plc-one")),
						plancheck.ExpectUnknownValue(approvalAddress, tfjsonpath.New("private_endpoint_id")),
						plancheck.ExpectUnknownValue(approvalAddress, tfjsonpath.New("endpoint_ip_address")),
					}},
					Check: check("10.0.2.5"),
				},
				{
					ResourceName: approvalAddress, ImportState: true, ImportStateVerify: true,
					// Import has no configuration, so the ARM ID uses Aiven's spelling.
					ImportStateVerifyIgnore: []string{"private_endpoint_id"},
					ImportStateCheck: func(states []*terraform.InstanceState) error {
						require.Len(t, states, 1)
						require.Equal(t, strings.ToLower(endpointID), states[0].Attributes["private_endpoint_id"])
						return nil
					},
				},
			},
		})
	})
}

func TestApprovalTerraformImport(t *testing.T) {
	const importBlock = `
import {
  to = aiven_azure_privatelink_connection_approval.test
  id = "test-project/test-service"
}
`
	checks := []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_5_0)}
	update := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
	}}
	noop := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	t.Run("approve a pending connection during import", func(t *testing.T) {
		client, _ := pendingApproval(t, "10.0.2.5")
		config := approvalConfig("10.0.2.5")
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			TerraformVersionChecks:   checks,
			Steps: []resource.TestStep{
				{Config: importBlock + config, ConfigPlanChecks: update, Check: approvalCheck("10.0.2.5")},
				{Config: config, ConfigPlanChecks: noop},
			},
		})
	})

	t.Run("update an imported active connection without reapproval", func(t *testing.T) {
		client := activeApprovalWithIPUpdate(t, "10.0.2.5")
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			TerraformVersionChecks:   checks,
			Steps: []resource.TestStep{
				{Config: importBlock + approvalConfig("10.0.2.4"), ConfigPlanChecks: noop, Check: approvalCheck("10.0.2.4")},
				{Config: approvalConfig("10.0.2.5"), ConfigPlanChecks: update, Check: approvalCheck("10.0.2.5")},
				{Config: approvalConfig("10.0.2.5"), ConfigPlanChecks: noop},
			},
		})
	})
}

func TestApprovalTerraformValidation(t *testing.T) {
	invalidIPv4 := regexp.MustCompile(`must\s+be\s+a\s+valid\s+IPv4\s+address`)
	nonPrivate := regexp.MustCompile(`must\s+be\s+a\s+private\s+IPv4\s+address`)

	t.Run("invalid inputs during plan", func(t *testing.T) {
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(avngen.NewMockClient(t)),
			Steps: []resource.TestStep{
				{Config: approvalConfig("::1"), PlanOnly: true, ExpectError: invalidIPv4},
				{Config: approvalConfig(""), PlanOnly: true, ExpectError: invalidIPv4},
				{Config: approvalConfig("100.64.0.4"), PlanOnly: true, ExpectError: nonPrivate},
				{
					Config:   approvalConfig("10.0.2.4", `private_endpoint_id = "plc-one"`),
					PlanOnly: true, ExpectError: regexp.MustCompile(`must\s+match\s+pattern`),
				},
			},
		})
	})

	t.Run("invalid IP known only during apply", func(t *testing.T) {
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(avngen.NewMockClient(t)),
			TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_4_0)},
			Steps: []resource.TestStep{{
				Config: approvalConfigWithAttributes("endpoint_ip_address = terraform_data.endpoint.output") +
					`resource "terraform_data" "endpoint" { input = "100.64.0.4" }`,
				ExpectError: nonPrivate,
			}},
		})
	})
}

func TestApprovalTerraformEndpointID(t *testing.T) {
	client, _ := approvalClient(t, activeConnection("10.0.2.4"))
	config := func(id string) string {
		return approvalConfig("10.0.2.4", fmt.Sprintf("private_endpoint_id = %q", id))
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: frameworkFactories(client),
		Steps: []resource.TestStep{
			{Config: approvalConfig("10.0.2.4"), Check: resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", endpointID)},
			{
				Config: config(strings.ToLower(endpointID)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", strings.ToLower(endpointID)),
			},
			{
				Config:      config(endpointID + "-other"),
				ExpectError: regexp.MustCompile(`private_endpoint_id\s+does\s+not\s+match`),
			},
		},
	})
}

func TestApprovalTerraformEndpointChangedDuringApply(t *testing.T) {
	client, _ := approvalClient(t, activeConnection("10.0.2.4"))
	config := approvalConfig("10.0.2.4", "private_endpoint_id = terraform_data.endpoint.output")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: frameworkFactories(client),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_4_0)},
		Steps: []resource.TestStep{
			{Config: approvalConfig("10.0.2.4")},
			{
				Config:      config + fmt.Sprintf(`resource "terraform_data" "endpoint" { input = %q }`, endpointID+"-other"),
				ExpectError: regexp.MustCompile(`private_endpoint_id\s+does\s+not\s+match`),
			},
		},
	})
}

func TestApprovalTerraformMultipleConnections(t *testing.T) {
	t.Run("read a saved connection but reject a new import", func(t *testing.T) {
		client, publish := approvalClient(t, activeConnection("10.0.2.4"))
		config := approvalConfig("10.0.2.4")
		var identityImport acc.IdentityImportVersionCheck
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
			Steps: []resource.TestStep{
				{Config: config, Check: approvalCheck("10.0.2.4")},
				{ResourceName: approvalAddress, ImportState: true, ImportStateVerify: true},
				{
					ResourceName: approvalAddress, ImportState: true,
					ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
				},
				{
					// A normal Read still has an ID, but a fresh import can no longer choose.
					PreConfig: func() {
						publish(activeConnection("10.0.2.4"), privatelink.ServicePrivatelinkAzureConnectionListOut{
							PrivatelinkConnectionId: "plc-two", State: privatelink.ConnectionStateTypePendingUserApproval,
						})
					},
					Config:           config,
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				},
				{
					ResourceName: approvalAddress, ImportState: true,
					ExpectError: regexp.MustCompile(`exactly\s+one\s+Azure\s+Private\s+Link\s+connection`),
				},
			},
		})
	})

	t.Run("second connection during create", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureRefresh(mock.Anything, "test-project", "test-service").Return(nil).Once()
		list := client.EXPECT().ServicePrivatelinkAzureConnectionList
		current := activeConnection("10.0.2.4")
		list(mock.Anything, "test-project", "test-service").
			Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{current}, nil).Once()
		// Aiven publishes the result of the refresh between discovery and adoption.
		list(mock.Anything, "test-project", "test-service").
			Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{current, {
				PrivatelinkConnectionId: "plc-two", PrivateEndpointId: endpointID + "-other", State: privatelink.ConnectionStateTypePendingUserApproval,
			}}, nil)
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(client),
			Steps: []resource.TestStep{{
				Config:      approvalConfig("10.0.2.4"),
				ExpectError: regexp.MustCompile(`exactly\s+one\s+Azure\s+Private\s+Link\s+connection`),
			}},
		})
	})
}

// Only the SDKv2 schema is needed to write legacy state. Live upgrades use the published provider.
func TestApprovalTerraformSDKState(t *testing.T) {
	noRefresh := &resource.AdditionalCLIOptions{Plan: resource.PlanOptions{NoRefresh: true}}
	noop := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	t.Run("upgrade and rollback", func(t *testing.T) {
		sdk := sdkApprovalFactories(t.Context(), "active")
		framework := frameworkFactories(activeApprovalWithIPUpdate(t, "10.0.2.5"))
		var rollback acc.IdentityImportVersionCheck
		config := func(ip string) string {
			return approvalConfig(ip, `timeouts {
    create  = "30m"
    read    = "2m"
    update  = "7m"
    delete  = "3m"
    default = "20m"
  }`)
		}
		checks := func(ip string) resource.TestCheckFunc {
			return resource.ComposeTestCheckFunc(
				approvalCheck(ip),
				resource.TestCheckResourceAttr(approvalAddress, "timeouts.create", "30m"),
				resource.TestCheckResourceAttr(approvalAddress, "timeouts.update", "7m"),
			)
		}
		resource.UnitTest(t, resource.TestCase{
			TerraformVersionChecks: []tfversion.TerraformVersionCheck{&rollback},
			Steps: []resource.TestStep{
				{ProtoV6ProviderFactories: sdk, Config: config("10.0.2.4"), Check: checks("10.0.2.4")},
				{ProtoV6ProviderFactories: framework, Config: config("10.0.2.4"), ConfigPlanChecks: noop, Check: checks("10.0.2.4")},
				{
					ProtoV6ProviderFactories: framework, Config: config("10.0.2.5"),
					ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(approvalAddress, tfjsonpath.New("private_endpoint_id"), knownvalue.StringExact(endpointID)),
					}},
					Check: checks("10.0.2.5"),
				},
				{
					ProtoV6ProviderFactories: sdk, Config: config("10.0.2.5"),
					ConfigPlanChecks: noop, Check: checks("10.0.2.5"), SkipFunc: rollback.SkipProviderRollback,
				},
				{ProtoV6ProviderFactories: framework, Config: config("10.0.2.5"), ConfigPlanChecks: noop, Check: checks("10.0.2.5")},
				{
					ProtoV6ProviderFactories: framework,
					ResourceName:             approvalAddress, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"timeouts"},
				},
			},
		})
	})

	// With -refresh=false the SDK state has no ARM ID until the IP update.
	const newIP = "10.0.2.5"
	for _, tc := range []struct {
		name, config string
		checks       []tfversion.TerraformVersionCheck
	}{
		{name: "known IP update without refresh", config: approvalConfig(newIP)},
		{
			name: "computed IP update without refresh",
			config: approvalConfigWithAttributes("endpoint_ip_address = terraform_data.ip.output") +
				fmt.Sprintf(`resource "terraform_data" "ip" { input = %q }`, newIP),
			checks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_4_0)},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := activeApprovalWithIPUpdate(t, newIP)
			resource.UnitTest(t, resource.TestCase{
				TerraformVersionChecks: tc.checks,
				AdditionalCLIOptions:   noRefresh,
				Steps: []resource.TestStep{
					{ProtoV6ProviderFactories: sdkApprovalFactories(t.Context(), "active"), Config: approvalConfig("10.0.2.4")},
					{
						ProtoV6ProviderFactories: frameworkFactories(client),
						Config:                   tc.config,
						Check: resource.ComposeTestCheckFunc(
							approvalCheck(newIP),
							resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", endpointID),
						),
					},
				},
			})
		})
	}

	t.Run("first endpoint check without refresh", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, "test-project", "test-service").
			Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{activeConnection("10.0.2.4")}, nil)
		// The old state has no ARM ID. Adding just that attribute must check the
		// selected connection even when Terraform skipped its normal refresh.
		resource.UnitTest(t, resource.TestCase{
			AdditionalCLIOptions: noRefresh,
			Steps: []resource.TestStep{
				{ProtoV6ProviderFactories: sdkApprovalFactories(t.Context(), "active"), Config: approvalConfig("10.0.2.4")},
				{
					ProtoV6ProviderFactories: frameworkFactories(client),
					Config:                   approvalConfig("10.0.2.4", fmt.Sprintf("private_endpoint_id = %q", endpointID+"-other")),
					ExpectError:              regexp.MustCompile(`private_endpoint_id\s+does\s+not\s+match`),
				},
			},
		})
	})

	t.Run("unmanaged IP", func(t *testing.T) {
		const remoteIP = "10.0.2.9"
		const ignore = `lifecycle { ignore_changes = [endpoint_ip_address] }`
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, "test-project", "test-service").
			Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{
				{PrivatelinkConnectionId: "plc-one", State: privatelink.ConnectionStateTypeActive, UserIPAddress: remoteIP},
			}, nil)
		sdk := sdkApprovalFactories(t.Context(), "active")
		framework := frameworkFactories(client)
		config := approvalConfigWithAttributes(ignore)
		// SDKv2 accepted ignored values even when empty or longer than the API's 15-character limit.
		emptyIP := approvalConfig("", ignore)
		ignoredIPv6 := approvalConfig("2001:db8:0:1::1234", ignore)
		resource.UnitTest(t, resource.TestCase{
			Steps: []resource.TestStep{
				{ProtoV6ProviderFactories: sdk, Config: approvalConfig("10.0.2.4")},
				{ProtoV6ProviderFactories: sdk, Config: config, ConfigPlanChecks: noop},
				{ProtoV6ProviderFactories: sdk, Config: ignoredIPv6, ConfigPlanChecks: noop},
				{ProtoV6ProviderFactories: sdk, Config: emptyIP, ConfigPlanChecks: noop},
				{ProtoV6ProviderFactories: framework, Config: emptyIP, ConfigPlanChecks: noop, Check: approvalCheck(remoteIP)},
				{ProtoV6ProviderFactories: framework, Config: ignoredIPv6, ConfigPlanChecks: noop, Check: approvalCheck(remoteIP)},
				{ProtoV6ProviderFactories: framework, Config: config, ConfigPlanChecks: noop, Check: approvalCheck(remoteIP)},
				// A timeout edit with the IP omitted also leaves the address managed outside Terraform.
				{ProtoV6ProviderFactories: framework, Config: approvalConfigWithAttributes(`timeouts { read = "3m" }`), Check: approvalCheck(remoteIP)},
			},
		})
	})

	// A pending SDKv2 import stored a null API address as an empty string.
	pendingImport := func(t *testing.T) resource.TestStep {
		return resource.TestStep{
			ProtoV6ProviderFactories: sdkApprovalFactories(t.Context(), "pending-user-approval"),
			Config:                   approvalConfig(""),
			Check:                    resource.TestCheckResourceAttr(approvalAddress, "endpoint_ip_address", ""),
		}
	}
	emptyPlan := resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	t.Run("pending import without refresh", func(t *testing.T) {
		// ignore_changes retains the empty IP even when the configuration supplies one.
		resource.UnitTest(t, resource.TestCase{
			AdditionalCLIOptions: noRefresh,
			Steps: []resource.TestStep{
				pendingImport(t),
				{
					ProtoV6ProviderFactories: frameworkFactories(avngen.NewMockClient(t)),
					Config:                   approvalConfig("10.0.2.4", `lifecycle { ignore_changes = [endpoint_ip_address] }`),
					PlanOnly:                 true,
					ConfigPlanChecks:         emptyPlan,
				},
			},
		})
	})

	t.Run("pending import with refresh", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, "test-project", "test-service").
			Return([]privatelink.ServicePrivatelinkAzureConnectionListOut{
				{PrivatelinkConnectionId: "plc-one", PrivateEndpointId: endpointID, State: privatelink.ConnectionStateTypePendingUserApproval},
			}, nil)
		resource.UnitTest(t, resource.TestCase{
			Steps: []resource.TestStep{
				pendingImport(t),
				{
					ProtoV6ProviderFactories: frameworkFactories(client),
					Config:                   approvalConfig(""),
					PlanOnly:                 true,
					ConfigPlanChecks:         emptyPlan,
				},
			},
		})
	})
}

// sdkApprovalFactories writes the state as SDKv2 did. Its production resource is removed.
func sdkApprovalFactories(ctx context.Context, state string) map[string]func() (tfprotov6.ProviderServer, error) {
	legacyWrite := func(_ context.Context, d *schema.ResourceData, _ any) sdkdiag.Diagnostics {
		d.SetId("test-project/test-service")
		if err := d.Set("privatelink_connection_id", "plc-one"); err != nil {
			return sdkdiag.FromErr(err)
		}
		return sdkdiag.FromErr(d.Set("state", state))
	}
	legacy := &schema.Provider{ResourcesMap: map[string]*schema.Resource{
		"aiven_azure_privatelink_connection_approval": {
			Schema: map[string]*schema.Schema{
				"project":                   schemautil.CommonSchemaProjectReference,
				"service_name":              schemautil.CommonSchemaServiceNameReference,
				"endpoint_ip_address":       {Type: schema.TypeString, Optional: true},
				"privatelink_connection_id": {Type: schema.TypeString, Computed: true},
				"state":                     {Type: schema.TypeString, Computed: true},
			},
			Timeouts:      schemautil.DefaultResourceTimeouts(),
			CreateContext: legacyWrite,
			UpdateContext: legacyWrite,
			ReadContext:   func(context.Context, *schema.ResourceData, any) sdkdiag.Diagnostics { return nil },
			DeleteContext: func(context.Context, *schema.ResourceData, any) sdkdiag.Diagnostics { return nil },
		},
	}}
	return map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": func() (tfprotov6.ProviderServer, error) {
			return tf5to6server.UpgradeServer(ctx, legacy.GRPCProvider)
		},
	}
}

func activeConnection(ip string) privatelink.ServicePrivatelinkAzureConnectionListOut {
	return privatelink.ServicePrivatelinkAzureConnectionListOut{
		PrivatelinkConnectionId: "plc-one", PrivateEndpointId: endpointID, State: privatelink.ConnectionStateTypeActive, UserIPAddress: ip,
	}
}

// Each test controls when the next API snapshot appears. Any unexpected write fails the test.
func approvalClient(t *testing.T, initial privatelink.ServicePrivatelinkAzureConnectionListOut) (*avngen.MockClient, func(...privatelink.ServicePrivatelinkAzureConnectionListOut)) {
	t.Helper()
	var saved atomic.Value
	publish := func(rows ...privatelink.ServicePrivatelinkAzureConnectionListOut) { saved.Store(rows) }
	publish(initial)
	client := avngen.NewMockClient(t)
	client.EXPECT().ServicePrivatelinkAzureRefresh(mock.Anything, "test-project", "test-service").Return(nil).Once()
	client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, "test-project", "test-service").
		RunAndReturn(func(context.Context, string, string) ([]privatelink.ServicePrivatelinkAzureConnectionListOut, error) {
			return saved.Load().([]privatelink.ServicePrivatelinkAzureConnectionListOut), nil
		})
	return client, publish
}

func pendingApproval(t *testing.T, ip string) (*avngen.MockClient, func(...privatelink.ServicePrivatelinkAzureConnectionListOut)) {
	t.Helper()
	pending := privatelink.ServicePrivatelinkAzureConnectionListOut{
		PrivatelinkConnectionId: "plc-one", PrivateEndpointId: strings.ToLower(endpointID),
		State: privatelink.ConnectionStateTypePendingUserApproval,
	}
	client, publish := approvalClient(t, pending)
	client.EXPECT().ServicePrivatelinkAzureConnectionApproval(mock.Anything, "test-project", "test-service", "plc-one").
		Run(func(context.Context, string, string, string) {
			connected := pending
			connected.State = privatelink.ConnectionStateTypeConnected
			publish(connected)
		}).Return(&privatelink.ServicePrivatelinkAzureConnectionApprovalOut{}, nil).Once()
	expectIPUpdate(client, publish, pending.PrivateEndpointId, ip)
	return client, publish
}

func activeApprovalWithIPUpdate(t *testing.T, ip string) *avngen.MockClient {
	t.Helper()
	client, publish := approvalClient(t, activeConnection("10.0.2.4"))
	expectIPUpdate(client, publish, endpointID, ip)
	return client
}

func expectIPUpdate(client *avngen.MockClient, publish func(...privatelink.ServicePrivatelinkAzureConnectionListOut), id, ip string) {
	active := activeConnection(ip)
	active.PrivateEndpointId = id
	client.EXPECT().ServicePrivatelinkAzureConnectionUpdate(mock.Anything, "test-project", "test-service", "plc-one",
		&privatelink.ServicePrivatelinkAzureConnectionUpdateIn{UserIPAddress: ip}).
		Run(func(context.Context, string, string, string, *privatelink.ServicePrivatelinkAzureConnectionUpdateIn) {
			publish(active)
		}).Return(&privatelink.ServicePrivatelinkAzureConnectionUpdateOut{
		PrivatelinkConnectionId: "plc-one", PrivateEndpointId: id,
		State: privatelink.ServicePrivatelinkAzureConnectionStateTypeActive, UserIPAddress: ip,
	}, nil).Once()
}
