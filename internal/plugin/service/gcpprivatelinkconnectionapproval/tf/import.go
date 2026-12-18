package tf

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/service/gcpprivatelinkconnectionapproval"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func init() {
	ResourceOptions.ImportState = importState
}

func parseApprovalID(id string) (project, serviceName, pscID string, err error) {
	count := strings.Count(id, "/") + 1
	if count != 2 && count != 3 {
		return "", "", "", fmt.Errorf("invalid approval ID %q: expected PROJECT/SERVICE_NAME or PROJECT/SERVICE_NAME/PSC_CONNECTION_ID", id)
	}
	parts, err := protocore.SplitResourceID(id, count)
	if err != nil {
		return "", "", "", err
	}
	for _, part := range parts {
		if part == "" {
			return "", "", "", fmt.Errorf("invalid approval ID %q: ID components must not be empty", id)
		}
	}
	if count == 3 {
		pscID = parts[2]
	}
	return parts[0], parts[1], pscID, nil
}

func importState(ctx context.Context, _ avngen.Client, req resource.ImportStateRequest, rsp *resource.ImportStateResponse) {
	project, serviceName, pscID, err := parseApprovalID(req.ID)
	if err != nil {
		rsp.Diagnostics.AddError("Invalid approval ID", err.Error())
		return
	}
	for name, value := range map[string]string{
		"id": protocore.BuildResourceID(project, serviceName), "project": project, "service_name": serviceName,
	} {
		rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root(name), value)...)
	}
	if pscID != "" {
		rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root("psc_connection_id"), pscID)...)
		if rsp.Private != nil {
			selector, err := json.Marshal(pscID)
			if err != nil {
				rsp.Diagnostics.AddError("Cannot record the imported PSC connection ID", err.Error())
				return
			}
			rsp.Diagnostics.Append(rsp.Private.SetKey(ctx, gcpprivatelinkconnectionapproval.ImportedPSCKey, selector)...)
		}
	}
}
