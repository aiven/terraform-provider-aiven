package tf

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	pluginvpc "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc"
)

// ImportProjectPeering preserves the optional legacy region suffix during string
// import. Read uses it to find the connection before returning a four-part ID.
func ImportProjectPeering(accountField, peerField string) func(context.Context, avngen.Client, resource.ImportStateRequest, *resource.ImportStateResponse) {
	return func(ctx context.Context, _ avngen.Client, req resource.ImportStateRequest, rsp *resource.ImportStateResponse) {
		id, err := pluginvpc.ParseProjectPeeringID(req.ID)
		if err != nil {
			rsp.Diagnostics.AddError("Invalid peering ID", err.Error())
			return
		}
		for name, value := range map[string]string{
			"id": req.ID, "project": id.Project, "project_vpc_id": id.ProjectVPCID,
			accountField: id.PeerCloudAccount, peerField: id.PeerVPC,
		} {
			rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root(name), value)...)
		}
	}
}
