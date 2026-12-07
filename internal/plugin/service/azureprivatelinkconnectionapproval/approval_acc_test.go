package azureprivatelinkconnectionapproval_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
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
	"github.com/kelseyhightower/envconfig"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

// AzureRM authenticates through its standard environment variables or Azure CLI.
// These values select the Aiven project and Azure tenant/subscription for the fixture.
type azureConfig struct {
	Project        string `envconfig:"AIVEN_PROJECT_NAME" required:"true"`
	TenantID       string `envconfig:"AZURE_TENANT_ID" required:"true"`
	SubscriptionID string `envconfig:"AZURE_SUBSCRIPTION_ID" required:"true"`
}

const azureEndpointIPConfig = `endpoint_ip_address = azurerm_private_endpoint.private_endpoint.private_service_connection[0].private_ip_address`

func TestAccAivenAzurePrivatelinkConnectionApproval_basic(t *testing.T) {
	testAccAzureApproval(t)
}

func TestAccAivenAzurePrivatelinkConnectionApproval_backwardCompat(t *testing.T) {
	acc.SkipIfNotAcc(t)
	t.Setenv(resource.EnvTfAccProviderNamespace, "aiven")

	var s azureConfig
	if err := envconfig.Process("", &s); err != nil {
		t.Skipf("Azure test configuration is missing: %s", err)
	}
	prefix := acc.RandName("plapproval")
	const address = "aiven_azure_privatelink_connection_approval.approval"
	config := testAccAzurePrivatelinkConnectionApprovalResource(prefix, &s, azureEndpointIPConfig+`
  private_endpoint_id = azurerm_private_endpoint.private_endpoint.id`)
	var endpointIP, connectionID string

	// SDKv2 refreshes on every poll, which can prevent the asynchronous build
	// from completing. Prepare an active connection with Framework instead.
	// This outer state owns the infrastructure and cleans it up after the
	// migration subtest, including when that subtest fails.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"azurerm": {Source: "hashicorp/azurerm", VersionConstraint: "=3.30.0"},
		},
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("aiven_project_vpc.project_vpc", "state", "ACTIVE"),
					resource.TestCheckResourceAttr("aiven_pg.pg", "state", "RUNNING"),
					resource.TestCheckResourceAttr("aiven_azure_privatelink.private_link", "state", "active"),
					resource.TestCheckResourceAttr(address, "id", s.Project+"/"+prefix+"-pg"),
					resource.TestCheckResourceAttr(address, "state", "active"),
					resource.TestCheckResourceAttrSet(address, "endpoint_ip_address"),
					resource.TestCheckResourceAttrSet(address, "privatelink_connection_id"),
					resource.TestCheckResourceAttrPair(address, "private_endpoint_id", "azurerm_private_endpoint.private_endpoint", "id"),
					func(state *terraform.State) error {
						attributes := state.RootModule().Resources[address].Primary.Attributes
						endpointIP = attributes["endpoint_ip_address"]
						connectionID = attributes["privatelink_connection_id"]
						return nil
					},
				),
				PostApplyFunc: func() {
					t.Run("importedState", func(t *testing.T) {
						testAccAzureApprovalImportedState(t, s.Project, prefix+"-pg", endpointIP, connectionID)
					})
				},
			},
			{
				ResourceName: "aiven_azure_privatelink.private_link", ImportState: true, ImportStateVerify: true,
			},
			{
				// Restore the Azure provider configuration before destroying the fixture.
				Config:           config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}

// These tests run Terraform with the generated API mock. Each scenario declares

const (
	approvalAddress = "aiven_azure_privatelink_connection_approval.test"
	endpointPrefix  = "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/test/providers/Microsoft.Network/privateEndpoints/"
	firstEndpoint   = endpointPrefix + "one"
	secondEndpoint  = endpointPrefix + "two"

	legacyProviderConfig = `
terraform {
  required_providers {
    aiven = { source = "aiven/aiven", version = "%s" }
  }
}
`
)

func approvalConfig(ip string, attributes ...string) string {
	return fmt.Sprintf(`
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = %q
  %s
}
`, ip, strings.Join(attributes, "\n  "))
}

func approvalSelector(endpointID string) string {
	return fmt.Sprintf("private_endpoint_id = %q", endpointID)
}

func approvalCheck(connectionID, endpointID, ip string) resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr(approvalAddress, "id", "test-project/test-service"),
		resource.TestCheckResourceAttr(approvalAddress, "privatelink_connection_id", connectionID),
		resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", endpointID),
		resource.TestCheckResourceAttr(approvalAddress, "state", "active"),
		resource.TestCheckResourceAttr(approvalAddress, "endpoint_ip_address", ip),
	)
}

func frameworkFactories(client avngen.Client) map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
	}
}

// Terraform exercises selection, in-place IP updates, replacement, import and state-only
// deletion against a saved API snapshot. No cloud credentials or services are needed.
func TestApprovalTerraformLifecycle(t *testing.T) {
	remote := &approvalRemote{connections: []privatelink.ServicePrivatelinkAzureConnectionListOut{
		{PrivatelinkConnectionId: "plc-one", PrivateEndpointId: firstEndpoint, State: privatelink.ConnectionStateTypePendingUserApproval},
	}}
	client := remote.client(t)
	noop := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}
	var identityImport acc.IdentityImportVersionCheck
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: frameworkFactories(client),
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
		Steps: []resource.TestStep{
			{
				// Approval can't be revoked, so the configuration must name the endpoint.
				Config: approvalConfig("10.0.2.4"), ExpectError: regexp.MustCompile(`set\s+private_endpoint_id`),
			},
			{
				Config: approvalConfig("10.0.2.4", approvalSelector(firstEndpoint)),
				Check:  approvalCheck("plc-one", firstEndpoint, "10.0.2.4"),
			},
			{
				ResourceName: approvalAddress, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			},
			{
				// SDKv2 configurations have no selector: the saved connection ID keeps
				// the selection, also when another endpoint appears.
				PreConfig: func() {
					remote.add(privatelink.ServicePrivatelinkAzureConnectionListOut{
						PrivatelinkConnectionId: "plc-two", PrivateEndpointId: secondEndpoint, State: privatelink.ConnectionStateTypePendingUserApproval,
					})
				},
				Config: approvalConfig("10.0.2.4"), ConfigPlanChecks: noop,
			},
			{Config: approvalConfig("10.0.2.4", approvalSelector(firstEndpoint)), ConfigPlanChecks: noop},
			{
				Config: approvalConfig("10.0.2.5", approvalSelector(firstEndpoint)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(approvalAddress, tfjsonpath.New("privatelink_connection_id"), knownvalue.StringExact("plc-one")),
				}},
				Check: approvalCheck("plc-one", firstEndpoint, "10.0.2.5"),
			},
			{
				// Another spelling of the same ARM ID only updates the state.
				Config: approvalConfig("10.0.2.5", approvalSelector(strings.ToLower(firstEndpoint))),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate),
				}},
				Check: approvalCheck("plc-one", strings.ToLower(firstEndpoint), "10.0.2.5"),
			},
			{
				Config: approvalConfig("10.0.3.4", approvalSelector(secondEndpoint)),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionDestroyBeforeCreate),
				}},
				Check: approvalCheck("plc-two", secondEndpoint, "10.0.3.4"),
			},
			{
				ResourceName: approvalAddress, ImportState: true, ImportStateId: "test-project/test-service/plc-two",
				ImportStateVerify: true,
			},
			{
				// The identity names the connection, so it selects one of several.
				ResourceName: approvalAddress, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
			},
			{
				ResourceName: approvalAddress, ImportState: true, ImportStateId: "test-project/test-service",
				ExpectError: regexp.MustCompile(`multiple\s+Azure\s+Private\s+Link\s+connections`),
			},
			{Config: approvalConfig("10.0.3.4", approvalSelector(secondEndpoint)), ConfigPlanChecks: noop},
		},
	})
	remote.mu.Lock()
	defer remote.mu.Unlock()
	require.Equal(t, []string{"plc-one", "plc-two"}, remote.approved)
	require.Equal(t, []string{"plc-one=10.0.2.4", "plc-one=10.0.2.5", "plc-two=10.0.3.4"}, remote.assigned)
	require.Len(t, remote.connections, 2, "destroying approval must preserve both consumer connections")
	// Create looks for its endpoint once per run. Reads and updates of a managed connection never refresh.
	require.Equal(t, 2, remote.refreshes)
}

func TestApprovalTerraformSelection(t *testing.T) {
	connections := []privatelink.ServicePrivatelinkAzureConnectionListOut{
		{PrivatelinkConnectionId: "plc-one", PrivateEndpointId: firstEndpoint, State: privatelink.ConnectionStateTypeActive, UserIPAddress: "10.0.2.4"},
		{PrivatelinkConnectionId: "plc-two", PrivateEndpointId: secondEndpoint, State: privatelink.ConnectionStateTypeConnected},
	}
	t.Run("create needs a selector", func(t *testing.T) {
		remote := &approvalRemote{connections: connections}
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(remote.client(t)),
			Steps: []resource.TestStep{
				{Config: approvalConfig("10.0.3.4"), ExpectError: regexp.MustCompile(`set\s+private_endpoint_id`)},
				{Config: approvalConfig("10.0.3.4", approvalSelector(secondEndpoint)), Check: approvalCheck("plc-two", secondEndpoint, "10.0.3.4")},
			},
		})
		require.Empty(t, remote.approved, "a connected endpoint is already approved")
	})
	t.Run("imported pending connection is approved on apply", func(t *testing.T) {
		remote := &approvalRemote{connections: []privatelink.ServicePrivatelinkAzureConnectionListOut{
			{PrivatelinkConnectionId: "plc-one", PrivateEndpointId: firstEndpoint, State: privatelink.ConnectionStateTypePendingUserApproval},
		}}
		config := approvalConfig("10.0.2.4", approvalSelector(firstEndpoint))
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(remote.client(t)),
			TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_5_0)},
			Steps: []resource.TestStep{
				{
					Config: config + "\nimport {\n  to = " + approvalAddress + "\n  id = \"test-project/test-service\"\n}\n",
					Check:  approvalCheck("plc-one", firstEndpoint, "10.0.2.4"),
				},
				{Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
			},
		})
		require.Equal(t, []string{"plc-one"}, remote.approved)
		require.Zero(t, remote.refreshes, "the imported connection is already listed")
	})
	t.Run("identity of a removed connection doesn't select the remaining one", func(t *testing.T) {
		remote := &approvalRemote{connections: connections[1:]}
		var identityImport acc.IdentityImportVersionCheck
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: frameworkFactories(remote.client(t)),
			TerraformVersionChecks:   []tfversion.TerraformVersionCheck{&identityImport},
			Steps: []resource.TestStep{{
				SkipFunc: identityImport.Skip,
				Config: approvalConfig("10.0.2.4") + `
import {
  to = ` + approvalAddress + `
  identity = {
    project                   = "test-project"
    service_name              = "test-service"
    privatelink_connection_id = "plc-one"
  }
}
`,
				ExpectError: regexp.MustCompile(`Cannot import non-existent remote object`),
			}},
		})
		require.Empty(t, remote.assigned)
	})
	t.Run("validation", func(t *testing.T) {
		for name, tc := range map[string]struct{ config, err string }{
			"IPv6 address":     {approvalConfig("::1"), "must be a valid IPv4 address"},
			"empty address":    {approvalConfig(""), "must be a valid IPv4 address"},
			"not an ARM ID":    {approvalConfig("10.0.2.4", approvalSelector("one")), "must match pattern"},
			"another ARM type": {approvalConfig("10.0.2.4", approvalSelector(strings.Replace(firstEndpoint, "privateEndpoints", "privateLinkServices", 1))), "must match pattern"},
			"missing address":  {strings.Replace(approvalConfig("10.0.2.4"), "endpoint_ip_address", "# endpoint_ip_address", 1), `"endpoint_ip_address" is required`},
		} {
			t.Run(name, func(t *testing.T) {
				resource.UnitTest(t, resource.TestCase{
					ProtoV6ProviderFactories: frameworkFactories(avngen.NewMockClient(t)),
					Steps:                    []resource.TestStep{{Config: tc.config, PlanOnly: true, ExpectError: regexp.MustCompile(tc.err)}},
				})
			})
		}
	})
}

// Terraform CLI exercises real SDK state and Framework planning/import with a saved API snapshot.
func TestApprovalTerraformSDKState(t *testing.T) {
	const typeName = "aiven_azure_privatelink_connection_approval"
	legacyWrite := func(_ context.Context, d *schema.ResourceData, _ any) sdkdiag.Diagnostics {
		d.SetId("test-project/test-service")
		if err := d.Set("privatelink_connection_id", "plc-one"); err != nil {
			return sdkdiag.FromErr(err)
		}
		return sdkdiag.FromErr(d.Set("state", "active"))
	}
	// Preserve the SDK schema as a fixture after removing its production resource.
	legacy := &schema.Provider{ResourcesMap: map[string]*schema.Resource{
		typeName: {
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
	remote := &approvalRemote{connections: []privatelink.ServicePrivatelinkAzureConnectionListOut{
		{PrivatelinkConnectionId: "plc-one", PrivateEndpointId: firstEndpoint, State: privatelink.ConnectionStateTypeActive, UserIPAddress: "10.0.2.4"},
	}}
	factories := frameworkFactories(remote.client(t))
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
			resource.TestCheckResourceAttr(approvalAddress, "id", "test-project/test-service"),
			resource.TestCheckResourceAttr(approvalAddress, "privatelink_connection_id", "plc-one"),
			resource.TestCheckResourceAttr(approvalAddress, "state", "active"),
			resource.TestCheckResourceAttr(approvalAddress, "endpoint_ip_address", ip),
			resource.TestCheckResourceAttr(approvalAddress, "timeouts.create", "30m"),
			resource.TestCheckResourceAttr(approvalAddress, "timeouts.update", "7m"),
		)
	}
	var identityImport acc.IdentityImportVersionCheck
	options := &resource.AdditionalCLIOptions{}
	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
		AdditionalCLIOptions:   options,
		Steps: []resource.TestStep{
			{
				ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
					"aiven": func() (tfprotov6.ProviderServer, error) {
						return tf5to6server.UpgradeServer(t.Context(), legacy.GRPCProvider)
					},
				},
				Config: config("10.0.2.4"), Check: checks("10.0.2.4"),
			},
			{
				// Check the upgrade plan without persisting a refreshed Framework state.
				ProtoV6ProviderFactories: factories,
				Config:                   config("10.0.2.4"),
				PlanOnly:                 true,
				ConfigPlanChecks:         resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
			{
				// The first apply must work with the SDK state, which has no ARM ID.
				PreConfig:                func() { options.Plan.NoRefresh = true },
				ProtoV6ProviderFactories: factories,
				Config:                   config("10.0.2.5"),
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate)}},
				Check:                    resource.ComposeTestCheckFunc(checks("10.0.2.5"), resource.TestCheckResourceAttr(approvalAddress, "private_endpoint_id", firstEndpoint)),
			},
			{
				PreConfig:                func() { options.Plan.NoRefresh = false },
				ProtoV6ProviderFactories: factories,
				ResourceName:             approvalAddress, ImportState: true, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"timeouts"},
			},
			{
				ProtoV6ProviderFactories: factories,
				ResourceName:             approvalAddress, ImportState: true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
				// Import has no stored timeouts. Applying this plan only saves the configured block.
				ExpectNonEmptyPlan: true,
				ImportPlanChecks:   resource.ImportPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(approvalAddress, plancheck.ResourceActionUpdate)}},
			},
			{
				ProtoV6ProviderFactories: factories,
				Config:                   config("10.0.2.5"),
				ConfigPlanChecks:         resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check:                    checks("10.0.2.5"),
			},
		},
	})
	require.Empty(t, remote.approved)
	require.Equal(t, []string{"plc-one=10.0.2.5"}, remote.assigned)
	require.Zero(t, remote.refreshes)
}

// approvalRemote is the saved connection list of one service with the transitions the API allows.
type approvalRemote struct {
	mu          sync.Mutex
	connections []privatelink.ServicePrivatelinkAzureConnectionListOut
	refreshes   int
	approved    []string // connection IDs
	assigned    []string // "connection ID=IP" of every accepted address
}

func (r *approvalRemote) add(connection privatelink.ServicePrivatelinkAzureConnectionListOut) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.connections = append(r.connections, connection)
}

func (r *approvalRemote) find(id string) (*privatelink.ServicePrivatelinkAzureConnectionListOut, error) {
	for i := range r.connections {
		if r.connections[i].PrivatelinkConnectionId == id {
			return &r.connections[i], nil
		}
	}
	return nil, avngen.Error{Status: http.StatusNotFound, Message: "Privatelink connection does not exist"}
}

func (r *approvalRemote) client(t *testing.T) *avngen.MockClient {
	t.Helper()
	client := avngen.NewMockClient(t)
	client.EXPECT().ServicePrivatelinkAzureRefresh(mock.Anything, "test-project", "test-service").
		RunAndReturn(func(context.Context, string, string) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.refreshes++
			return nil
		}).Maybe()
	client.EXPECT().ServicePrivatelinkAzureConnectionList(mock.Anything, "test-project", "test-service").
		RunAndReturn(func(context.Context, string, string) ([]privatelink.ServicePrivatelinkAzureConnectionListOut, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			return append([]privatelink.ServicePrivatelinkAzureConnectionListOut(nil), r.connections...), nil
		}).Maybe()
	client.EXPECT().ServicePrivatelinkAzureConnectionApproval(mock.Anything, "test-project", "test-service", mock.Anything).
		RunAndReturn(func(_ context.Context, _, _, id string) (*privatelink.ServicePrivatelinkAzureConnectionApprovalOut, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			connection, err := r.find(id)
			if err != nil {
				return nil, err
			}
			if connection.State != privatelink.ConnectionStateTypePendingUserApproval {
				return nil, avngen.Error{Status: http.StatusConflict, Message: "Privatelink connection state is " + string(connection.State)}
			}
			// The build that approval queues accepts the endpoint in Azure before the next read.
			connection.State, connection.UserIPAddress = privatelink.ConnectionStateTypeConnected, ""
			r.approved = append(r.approved, id)
			return &privatelink.ServicePrivatelinkAzureConnectionApprovalOut{
				PrivatelinkConnectionId: id, PrivateEndpointId: connection.PrivateEndpointId,
				State: privatelink.ServicePrivatelinkAzureConnectionApprovalStateTypeUserApproved,
			}, nil
		}).Maybe()
	client.EXPECT().ServicePrivatelinkAzureConnectionUpdate(mock.Anything, "test-project", "test-service", mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context, _, _, id string, in *privatelink.ServicePrivatelinkAzureConnectionUpdateIn) (*privatelink.ServicePrivatelinkAzureConnectionUpdateOut, error) {
			r.mu.Lock()
			defer r.mu.Unlock()
			connection, err := r.find(id)
			switch {
			case err != nil:
				return nil, err
			case connection.State != privatelink.ConnectionStateTypeConnected && connection.State != privatelink.ConnectionStateTypeActive:
				return nil, avngen.Error{Status: http.StatusConflict, Message: "Privatelink connection state is " + string(connection.State)}
			case connection.UserIPAddress == in.UserIPAddress:
				return nil, avngen.Error{Status: http.StatusConflict, Message: "No changes to apply"}
			}
			connection.State, connection.UserIPAddress = privatelink.ConnectionStateTypeActive, in.UserIPAddress
			r.assigned = append(r.assigned, id+"="+in.UserIPAddress)
			return &privatelink.ServicePrivatelinkAzureConnectionUpdateOut{
				PrivatelinkConnectionId: id, PrivateEndpointId: connection.PrivateEndpointId,
				State: privatelink.ServicePrivatelinkAzureConnectionStateTypeActive, UserIPAddress: in.UserIPAddress,
			}, nil
		}).Maybe()
	return client
}

func testAccAzureApprovalImportedState(t *testing.T, project, service, endpointIP, connectionID string) {
	t.Helper()

	const address = "aiven_azure_privatelink_connection_approval.approval"
	config := func(ip string) string {
		return fmt.Sprintf(`
resource "aiven_azure_privatelink_connection_approval" "approval" {
  project             = %q
  service_name        = %q
  endpoint_ip_address = %q
}`, project, service, ip)
	}
	checks := func(ip string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(address, "id", project+"/"+service),
			resource.TestCheckResourceAttr(address, "project", project),
			resource.TestCheckResourceAttr(address, "service_name", service),
			resource.TestCheckResourceAttr(address, "privatelink_connection_id", connectionID),
			resource.TestCheckResourceAttr(address, "endpoint_ip_address", ip),
			resource.TestCheckResourceAttr(address, "state", "active"),
		)
	}
	steps := acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
		TFConfig: config(endpointIP), OldProviderVersion: "4.66.0", Checks: checks(endpointIP),
	})
	steps[1].ConfigPlanChecks.PreApply = []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}
	var identityImport acc.IdentityImportVersionCheck
	rollback := acc.ProviderRollbackSteps(t, steps[0], steps[1], &identityImport)

	// Start with a fresh state containing only the approval imported by SDKv2.
	// Persist it so the following Framework step reads the SDK import result.
	steps[0].ResourceName = address
	steps[0].ImportState = true
	steps[0].ImportStateId = project + "/" + service
	steps[0].ImportStatePersist = true
	steps[0].Check = nil
	// Persisted import uses the raw Config after init, so include the provider
	// source explicitly instead of relying on the harness-generated block.
	steps[0].Config = fmt.Sprintf(legacyProviderConfig, "4.66.0") + steps[0].Config
	steps[0].ImportStateCheck = func(states []*terraform.InstanceState) error {
		require.Len(t, states, 1)
		require.Equal(t, project+"/"+service, states[0].ID)
		require.Equal(t, project, states[0].Attributes["project"])
		require.Equal(t, service, states[0].Attributes["service_name"])
		require.Equal(t, connectionID, states[0].Attributes["privatelink_connection_id"])
		require.Equal(t, endpointIP, states[0].Attributes["endpoint_ip_address"])
		require.Equal(t, "active", states[0].Attributes["state"])
		return nil
	}
	alternateIP := "10.0.2.250"
	if endpointIP == alternateIP {
		alternateIP = "10.0.2.249"
	}
	current := steps[1]
	steps = append(steps, rollback...)
	steps = append(steps,
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			Config:                   config(alternateIP), Check: checks(alternateIP),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			}},
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			Config:                   config(endpointIP), Check: checks(endpointIP),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
			}},
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ResourceName:             address, ImportState: true, ImportStateVerify: true,
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
			ResourceName:             address, ImportState: true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
		},
		current,
	)
	// Approval Delete only removes state; the outer test owns the endpoint.
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
		Steps:                  steps,
	})
}

func testAccAzureApproval(t *testing.T) {
	t.Helper()
	acc.SkipIfNotAcc(t)

	var s azureConfig
	if err := envconfig.Process("", &s); err != nil {
		t.Skipf("Azure test configuration is missing: %s", err)
	}
	prefix := acc.RandName("plapproval")
	const address = "aiven_azure_privatelink_connection_approval.approval"
	legacyConfig := testAccAzurePrivatelinkConnectionApprovalResource(prefix, &s, azureEndpointIPConfig)
	config := testAccAzurePrivatelinkConnectionApprovalResource(prefix, &s, azureEndpointIPConfig+`
  private_endpoint_id = azurerm_private_endpoint.private_endpoint.id`)
	providers := map[string]resource.ExternalProvider{
		"azurerm": {Source: "hashicorp/azurerm", VersionConstraint: "=3.30.0"},
	}
	var connectionID, endpointID string
	checks := resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttr("aiven_project_vpc.project_vpc", "state", "ACTIVE"),
		resource.TestCheckResourceAttr("aiven_pg.pg", "state", "RUNNING"),
		resource.TestCheckResourceAttr("aiven_azure_privatelink.private_link", "state", "active"),
		resource.TestCheckResourceAttr(address, "state", "active"),
		resource.TestCheckResourceAttr(address, "id", s.Project+"/"+prefix+"-pg"),
		resource.TestCheckResourceAttrSet(address, "endpoint_ip_address"),
		resource.TestCheckResourceAttrSet(address, "privatelink_connection_id"),
		resource.TestCheckResourceAttrSet("azurerm_private_endpoint.private_endpoint", "id"),
		func(state *terraform.State) error {
			attributes := state.RootModule().Resources[address].Primary.Attributes
			id := attributes["privatelink_connection_id"]
			if connectionID != "" && id != connectionID {
				return fmt.Errorf("connection ID changed from %q to %q", connectionID, id)
			}
			connectionID, endpointID = id, attributes["private_endpoint_id"]
			return nil
		},
	)
	current := resource.TestStep{
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories, ExternalProviders: providers,
		Config: config, Check: checks,
	}
	steps := []resource.TestStep{current}
	var identityImport acc.IdentityImportVersionCheck
	published := resource.TestStep{
		ExternalProviders: map[string]resource.ExternalProvider{
			"aiven": acc.ExternalAivenProvider(t, "4.65.1"), "azurerm": providers["azurerm"],
		},
		Check: checks,
	}
	// Roll back the whole fixture, including the parent Azure Private Link.
	rollback := acc.ProviderRollbackSteps(t, published, current, &identityImport)
	rollback[0].Config = legacyConfig
	steps = append(steps, rollback...)
	update := current
	update.Config = testAccAzurePrivatelinkConnectionApprovalResource(prefix, &s, azureEndpointIPConfig+` == "10.0.2.250" ? "10.0.2.249" : "10.0.2.250"`)
	update.ConfigPlanChecks = resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
		plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
	}}
	restore := current
	restore.ConfigPlanChecks = update.ConfigPlanChecks
	steps = append(steps, update, restore,
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories, ExternalProviders: providers,
			ResourceName: address, ImportState: true, ImportStateVerify: true,
			// ARM IDs are case-insensitive: an import has Aiven's spelling, the state has AzureRM's.
			ImportStateVerifyIgnore: []string{"private_endpoint_id"},
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				require.Len(t, states, 1)
				require.True(t, strings.EqualFold(endpointID, states[0].Attributes["private_endpoint_id"]))
				return nil
			},
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories, ExternalProviders: providers,
			ResourceName: address, ImportState: true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories, ExternalProviders: providers,
			ResourceName: "aiven_azure_privatelink.private_link", ImportState: true, ImportStateVerify: true,
		},
		resource.TestStep{
			ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories, ExternalProviders: providers,
			ResourceName: "aiven_azure_privatelink.private_link", ImportState: true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity, SkipFunc: identityImport.Skip,
		},
	)
	// Restore the Azure provider configuration after import, before destroying the fixture.
	current.ConfigPlanChecks.PreApply = []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}
	steps = append(steps, current)
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{&identityImport},
		PreCheck:               func() { acc.TestAccPreCheck(t) },
		Steps:                  steps,
	})
}

func testAccAzurePrivatelinkConnectionApprovalResource(prefix string, s *azureConfig, endpointConfig string) string {
	return fmt.Sprintf(`
data "aiven_project" "project" {
  project = %[2]q
}

provider "azurerm" {
  features {}
  tenant_id       = %[3]q
  subscription_id = %[4]q
}

resource "aiven_project_vpc" "project_vpc" {
  project      = data.aiven_project.project.project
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

resource "aiven_pg" "pg" {
  service_name   = "%[1]s-pg"
  project        = data.aiven_project.project.project
  project_vpc_id = aiven_project_vpc.project_vpc.id
  cloud_name     = aiven_project_vpc.project_vpc.cloud_name
  plan           = "startup-4"
  static_ips     = [for sip in aiven_static_ip.static_ips : sip.static_ip_address_id]

  pg_user_config {
    static_ips = true

    privatelink_access {
      pg        = true
      pgbouncer = true
    }
  }
}

resource "aiven_azure_privatelink" "private_link" {
  project      = data.aiven_project.project.project
  service_name = aiven_pg.pg.service_name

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
    name                           = aiven_pg.pg.service_name
    request_message                = aiven_pg.pg.service_name
    private_connection_resource_id = aiven_azure_privatelink.private_link.azure_service_id
    is_manual_connection           = true
  }

  depends_on = [
    aiven_azure_privatelink.private_link,
  ]
}

resource "aiven_azure_privatelink_connection_approval" "approval" {
  project      = data.aiven_project.project.project
  service_name = aiven_pg.pg.service_name
  %[5]s
}`, prefix, s.Project, s.TenantID, s.SubscriptionID, endpointConfig)
}
