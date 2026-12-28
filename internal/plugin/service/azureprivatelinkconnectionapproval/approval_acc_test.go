package azureprivatelinkconnectionapproval_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aiven/go-client-codegen/handler/privatelink"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
	"github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/vpc"
)

const (
	approvalAPIPath = "/v1/project/test-project/service/test-service/privatelink/azure"
	endpointID      = "/subscriptions/00000000-0000-4000-8000-000000000000/resourceGroups/rg/providers/Microsoft.Network/privateEndpoints/first"
)

func sdkFactories(t *testing.T, transport http.RoundTripper) map[string]func() (tfprotov6.ProviderServer, error) {
	t.Helper()
	client := script.SDKClient(t, transport, map[string]string{
		"GET " + approvalAPIPath + "/connections":                  "ServicePrivatelinkAzureConnectionList",
		"POST " + approvalAPIPath + "/refresh":                     "ServicePrivatelinkAzureRefresh",
		"POST " + approvalAPIPath + "/connections/plc-one/approve": "ServicePrivatelinkAzureConnectionApproval",
		"PUT " + approvalAPIPath + "/connections/plc-one":          "ServicePrivatelinkAzureConnectionUpdate",
	})
	return map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": func() (tfprotov6.ProviderServer, error) {
			p := &schema.Provider{
				ResourcesMap: map[string]*schema.Resource{
					"aiven_azure_privatelink_connection_approval": vpc.ResourceAzurePrivatelinkConnectionApproval(),
				},
				ConfigureContextFunc: func(context.Context, *schema.ResourceData) (any, diag.Diagnostics) { return client, nil },
			}
			return tf5to6server.UpgradeServer(t.Context(), p.GRPCProvider)
		},
	}
}

func TestApprovalTerraformScript(t *testing.T) {
	pending := scriptConnection("pending-user-approval", nil)
	importBlock := []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_5_0)}

	t.Run("basic", func(t *testing.T) {
		runApprovalScript(t, "testdata/basic.md", pending, "10.0.2.4", nil)
	})

	t.Run("pending_import", func(t *testing.T) {
		runApprovalScript(t, "testdata/pending_import.md", pending, "10.0.2.5", importBlock)
	})

	t.Run("ip_update", func(t *testing.T) {
		// SDKv2 waits for connected even when the connection is already active.
		active := scriptConnection("active", "10.0.2.4")
		runApprovalScript(t, "testdata/ip_update.md", active, "10.0.2.4", importBlock)
	})
}

func approvalScriptAPI(t *testing.T, connection func() any) *http.ServeMux {
	t.Helper()
	api := http.NewServeMux()
	api.HandleFunc("POST "+approvalAPIPath+"/refresh", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"message":"refreshed"}`)
	})
	api.HandleFunc("GET "+approvalAPIPath+"/connections", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": []any{connection()}})
	})
	api.Handle("/", script.NoAPICalls(t))
	return api
}

// Aiven can return a different casing from AzureRM and an explicit null until PUT.
func scriptConnection(state string, ip any) map[string]any {
	return map[string]any{
		"privatelink_connection_id": "plc-one", "private_endpoint_id": strings.ToLower(endpointID),
		"state": state, "user_ip_address": ip,
	}
}

// The local API publishes each successful write on the next list.
func runApprovalScript(t *testing.T, file string, initial map[string]any, finalIP string, checks []tfversion.TerraformVersionCheck) {
	t.Helper()
	const path = approvalAPIPath + "/connections/plc-one"
	var saved atomic.Value
	saved.Store(initial)
	api := approvalScriptAPI(t, saved.Load)
	api.HandleFunc("POST "+path+"/approve", func(w http.ResponseWriter, _ *http.Request) {
		assert.Equal(t, scriptConnection("pending-user-approval", nil), saved.Load())
		saved.Store(scriptConnection("connected", nil))
		_ = json.NewEncoder(w).Encode(scriptConnection("user-approved", nil))
	})
	api.HandleFunc("PUT "+path, func(w http.ResponseWriter, r *http.Request) {
		var in privatelink.ServicePrivatelinkAzureConnectionUpdateIn
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		assert.Contains(t, []string{"connected", "active"}, saved.Load().(map[string]any)["state"])
		saved.Store(scriptConnection("active", in.UserIPAddress))
		_ = json.NewEncoder(w).Encode(saved.Load())
	})

	script.RunUnit(t, file, script.UnitOptions{
		Options: script.Options{
			Vars:                   map[string]string{"endpoint_id": endpointID, "aiven_endpoint_id": strings.ToLower(endpointID)},
			TerraformVersionChecks: checks,
		},
		ProviderFactories: sdkFactories,
		API:               api,
	})
	require.Equal(t, scriptConnection("active", finalIP), saved.Load(), "destroying the approval must preserve the connection")
}
