package tf

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	pluginvpc "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	ResourceOptions.ImportState = importState
}

func importState(ctx context.Context, client avngen.Client, req resource.ImportStateRequest, rsp *resource.ImportStateResponse) {
	id, err := pluginvpc.ParseProjectPeeringID(req.ID)
	if err != nil {
		rsp.Diagnostics.AddError("Invalid peering ID", err.Error())
		return
	}
	region, err := id.ResolveRegion(ctx, client)
	if err != nil {
		rsp.Diagnostics.AddError("Unable to resolve peering region", err.Error())
		return
	}
	for name, value := range map[string]string{
		"id": req.ID, "project": id.Project, "project_vpc_id": id.ProjectVPCID,
		"vpc_id":         protocore.BuildResourceID(id.Project, id.ProjectVPCID),
		"aws_account_id": id.PeerCloudAccount, "aws_vpc_id": id.PeerVPC, "aws_vpc_region": region,
	} {
		rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root(name), value)...)
	}
}
