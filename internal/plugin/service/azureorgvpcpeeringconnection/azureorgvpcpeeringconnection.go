package azureorgvpcpeeringconnection

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/organizationvpc"

	pluginvpc "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func flattenModifier(ctx context.Context, _ avngen.Client) protocore.MapModifier {
	return pluginvpc.PendingPeerWarning(ctx, "Azure")
}

func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	organizationID := d.Get("organization_id").(string)
	organizationVPCID := d.Get("organization_vpc_id").(string)
	azureSubscriptionID := d.Get("azure_subscription_id").(string)
	vnetName := d.Get("vnet_name").(string)
	resourceGroup := d.Get("peer_resource_group").(string)

	return pluginvpc.DeleteOrgVPCPeeringConnection(
		ctx,
		client,
		organizationID,
		organizationVPCID,
		"Azure",
		func(connection *organizationvpc.OrganizationVpcGetPeeringConnectionOut) bool {
			return connection.PeerCloudAccount == azureSubscriptionID &&
				connection.PeerVpc == vnetName &&
				connection.PeerResourceGroup == resourceGroup
		},
	)
}
