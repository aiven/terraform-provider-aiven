package tf

import (
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/vpc"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/service/azurevpcpeeringconnection"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const testID = "project/vpc/subscription/network"

func TestCreateViewResourceGroup(t *testing.T) {
	client := avngen.NewMockClient(t)
	d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, protocore.WithPlan(testConfig()))
	require.NoError(t, err)
	client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{CloudName: "azure-westeurope"}, nil).Once()
	client.EXPECT().VpcPeeringConnectionCreate(t.Context(), "project", "vpc", &vpc.VpcPeeringConnectionCreateIn{
		PeerCloudAccount: "subscription", PeerVpc: "network", PeerResourceGroup: new("group"),
		PeerAzureAppId: new("app"), PeerAzureTenantId: new("tenant"),
	}).Return(&vpc.VpcPeeringConnectionCreateOut{}, nil).Once()
	require.NoError(t, azurevpcpeeringconnection.Resource.Create(t.Context(), client, d))
	require.Equal(t, testID, d.ID(), "successful Create must checkpoint the ID before Read")
	client.EXPECT().VpcGet(t.Context(), "project", "vpc").
		Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{testConnection()}}, nil).Once()
	require.NoError(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d))
	require.Equal(t, testID, d.ID(), "resource group must not become a new ID component")
}

func TestReadViewLegacyStateAndImport(t *testing.T) {
	t.Run("import", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		r := terraform.NewResource(ResourceOptions).(resource.ResourceWithImportState)
		sch := resourceSchema(t.Context())
		imported := resource.ImportStateResponse{State: tfsdk.State{
			Schema: sch,
			Raw:    tftypes.NewValue(sch.Type().TerraformType(t.Context()), nil),
		}}
		r.ImportState(t.Context(), resource.ImportStateRequest{ID: testID}, &imported)
		require.False(t, imported.Diagnostics.HasError(), "%v", imported.Diagnostics)
		d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, terraform.WithState(imported.State))
		require.NoError(t, err)
		connection := testConnection()
		connection.PeeringConnectionId = new("aiven-api-id")
		connection.StateInfo = map[string]any{"message": "ready", "attempts": 2}
		decoy := connection
		decoy.PeerCloudAccount = "other-subscription"
		client.EXPECT().VpcGet(t.Context(), "project", "vpc").
			Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{decoy, connection}}, nil).Once()
		require.NoError(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d))
		require.Equal(t, testID, d.ID())
		for name, value := range testConfig() {
			require.Equal(t, value, d.Get(name), name)
		}
		require.Empty(t, d.Get("peering_connection_id"), "the API ID is not the SDK's reserved cloud ID")
		require.Equal(t, "2", d.Get("state_info.attempts"))
	})

	t.Run("identity import", func(t *testing.T) {
		r := terraform.NewResource(ResourceOptions)
		var identitySchema resource.IdentitySchemaResponse
		r.(resource.ResourceWithIdentity).IdentitySchema(t.Context(), resource.IdentitySchemaRequest{}, &identitySchema)
		identity := &tfsdk.ResourceIdentity{
			Schema: identitySchema.IdentitySchema,
			Raw:    tftypes.NewValue(identitySchema.IdentitySchema.Type().TerraformType(t.Context()), nil),
		}
		for name, value := range map[string]string{"project": "project", "project_vpc_id": "vpc", "azure_subscription_id": "subscription", "vnet_name": "network"} {
			diags := identity.SetAttribute(t.Context(), path.Root(name), value)
			require.False(t, diags.HasError(), "%v", diags)
		}
		sch := resourceSchema(t.Context())
		imported := resource.ImportStateResponse{State: tfsdk.State{
			Schema: sch, Raw: tftypes.NewValue(sch.Type().TerraformType(t.Context()), nil),
		}}
		r.(resource.ResourceWithImportState).ImportState(t.Context(), resource.ImportStateRequest{Identity: identity}, &imported)
		require.False(t, imported.Diagnostics.HasError(), "%v", imported.Diagnostics)
		d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, terraform.WithState(imported.State))
		require.NoError(t, err)
		client := avngen.NewMockClient(t)
		client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{testConnection()}}, nil).Once()
		require.NoError(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d))
		require.Equal(t, testID, d.ID())
		for name, value := range testConfig() {
			require.Equal(t, value, d.Get(name), name)
		}
	})

	t.Run("SDK state", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, protocore.WithState(map[string]any{
			"id": testID, "peer_resource_group": "group", "peering_connection_id": "",
		}))
		require.NoError(t, err)
		connection := testConnection()
		connection.PeeringConnectionId = new("aiven-api-id")
		connection.StateInfo = map[string]any{"message": "ready", "attempts": 2}
		otherSubscription := connection
		otherSubscription.PeerCloudAccount = "other-subscription"
		otherGroup := connection
		otherGroup.PeerResourceGroup = "other-group"
		client.EXPECT().VpcGet(t.Context(), "project", "vpc").
			Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{otherSubscription, otherGroup, connection}}, nil).Once()
		require.NoError(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d))
		require.Equal(t, testID, d.ID())
		for name, value := range testConfig() {
			require.Equal(t, value, d.Get(name), name)
		}
		require.Empty(t, d.Get("peering_connection_id"), "the API ID is not the SDK's reserved cloud ID")
		require.IsType(t, "", d.Get("peering_connection_id"), "preserve the legacy empty string")
		require.Equal(t, "2", d.Get("state_info.attempts"))
	})
}

func TestDatasourceReadViewMatchesAllKeys(t *testing.T) {
	fields := []string{"account", "network", "group", "app", "tenant"}
	connections := make([]vpc.PeeringConnectionOut, 0, len(fields))
	for _, field := range fields {
		decoy := testConnection()
		switch field {
		case "account":
			decoy.PeerCloudAccount = "wrong"
		case "network":
			decoy.PeerVpc = "wrong"
		case "group":
			decoy.PeerResourceGroup = "wrong"
		case "app":
			decoy.PeerAzureAppId = "wrong"
		case "tenant":
			decoy.PeerAzureTenantId = "wrong"
		}
		connections = append(connections, decoy)
	}

	t.Run("found", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		d, err := protocore.NewData(azurevpcpeeringconnection.DataSource.Schema, azurevpcpeeringconnection.DataSource.IdentityFields, protocore.WithIsDataSource(), protocore.WithConfig(testConfig(), testConfig()))
		require.NoError(t, err)
		client.EXPECT().VpcGet(t.Context(), "project", "vpc").
			Return(&vpc.VpcGetOut{PeeringConnections: append(connections, testConnection())}, nil).Once()
		require.NoError(t, azurevpcpeeringconnection.DataSource.Read(t.Context(), client, d))
		require.Equal(t, testID, d.ID())
	})

	t.Run("not found", func(t *testing.T) {
		client := avngen.NewMockClient(t)
		d, err := protocore.NewData(azurevpcpeeringconnection.DataSource.Schema, azurevpcpeeringconnection.DataSource.IdentityFields, protocore.WithIsDataSource(), protocore.WithConfig(testConfig(), testConfig()))
		require.NoError(t, err)
		client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{PeeringConnections: connections}, nil).Once()
		require.ErrorIs(t, azurevpcpeeringconnection.DataSource.Read(t.Context(), client, d), protocore.ErrNotFound)
	})
}

func TestReadViewRejectsAmbiguousImport(t *testing.T) {
	client := avngen.NewMockClient(t)
	d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, protocore.WithState(map[string]any{"id": testID}))
	require.NoError(t, err)
	other := testConnection()
	other.PeerResourceGroup = "other-group"
	client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{other, testConnection()}}, nil).Once()
	require.ErrorIs(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d), protocore.ErrMultiple)
	require.Equal(t, testID, d.ID())
}

func TestDeleteViewResourceGroup(t *testing.T) {
	for _, group := range []string{"", "group"} {
		t.Run("group="+group, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, protocore.WithState(map[string]any{
				"id": testID, "peer_resource_group": group, "azure_subscription_id": "stale", "vnet_name": "stale",
			}))
			require.NoError(t, err)
			if group == "" {
				client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{testConnection()}}, nil).Once()
			}
			client.EXPECT().VpcPeeringConnectionWithResourceGroupDelete(t.Context(), "project", "vpc", "subscription", "group", "network").
				Return(&vpc.VpcPeeringConnectionWithResourceGroupDeleteOut{}, nil).Once()
			require.NoError(t, azurevpcpeeringconnection.Resource.Delete(t.Context(), client, d))
		})
	}
}

func TestReadViewDuringDeletion(t *testing.T) {
	client := avngen.NewMockClient(t)
	state := testConfig()
	state["id"] = testID
	d, err := protocore.NewData(azurevpcpeeringconnection.Resource.Schema, azurevpcpeeringconnection.Resource.IdentityFields, protocore.WithState(state))
	require.NoError(t, err)

	// Azure clears these IDs when deletion starts, but VpcGet still lists the connection.
	// The generated client decodes the API's null strings as empty strings.
	connection := testConnection()
	connection.State = vpc.VpcPeeringConnectionStateTypeDeleting
	connection.PeerAzureAppId, connection.PeerAzureTenantId = "", ""
	client.EXPECT().VpcGet(t.Context(), "project", "vpc").
		Return(&vpc.VpcGetOut{PeeringConnections: []vpc.PeeringConnectionOut{connection}}, nil).Once()
	require.NoError(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d))
	require.Equal(t, testID, d.ID())
	require.Equal(t, "DELETING", d.Get("state"))
	require.Equal(t, "group", d.Get("peer_resource_group"))
	// Stored as null, not "": the cleared IDs are unset.
	for _, key := range []string{"peer_azure_app_id", "peer_azure_tenant_id"} {
		_, ok := d.GetOk(key)
		require.False(t, ok, key)
	}

	client.EXPECT().VpcGet(t.Context(), "project", "vpc").Return(&vpc.VpcGetOut{}, nil).Once()
	require.ErrorIs(t, azurevpcpeeringconnection.Resource.Read(t.Context(), client, d), protocore.ErrNotFound)
}

func testConfig() map[string]any {
	return map[string]any{
		"vpc_id": "project/vpc", "azure_subscription_id": "subscription", "vnet_name": "network",
		"peer_resource_group": "group", "peer_azure_app_id": "app", "peer_azure_tenant_id": "tenant",
	}
}

func testConnection() vpc.PeeringConnectionOut {
	return vpc.PeeringConnectionOut{
		PeerCloudAccount: "subscription", PeerVpc: "network", PeerResourceGroup: "group",
		PeerAzureAppId: "app", PeerAzureTenantId: "tenant", State: vpc.VpcPeeringConnectionStateTypeActive,
	}
}
