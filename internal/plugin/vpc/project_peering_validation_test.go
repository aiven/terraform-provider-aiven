package vpc_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	awsvpcpeeringconnectiontf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/awsvpcpeeringconnection/tf"
	azurevpcpeeringconnectiontf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/azurevpcpeeringconnection/tf"
	gcpvpcpeeringconnectiontf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/gcpvpcpeeringconnection/tf"
	transitgatewayvpcattachmenttf "github.com/aiven/terraform-provider-aiven/internal/plugin/service/transitgatewayvpcattachment/tf"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const validVPCUUID = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"

func TestProjectPeeringVPCSelectorsValidation(t *testing.T) {
	for name, sch := range peeringSchemas() {
		t.Run(name, func(t *testing.T) {
			for _, field := range []string{"vpc_id", "project_vpc_id"} {
				t.Run(field, func(t *testing.T) {
					prefix := ""
					if field == "vpc_id" {
						prefix = "project/"
					}
					t.Run("lowercase", func(t *testing.T) {
						checkPeeringString(t, sch, field, prefix+validVPCUUID, false)
					})
					t.Run("uppercase", func(t *testing.T) {
						checkPeeringString(t, sch, field, prefix+strings.ToUpper(validVPCUUID), true)
					})
					t.Run("malformed UUID", func(t *testing.T) {
						checkPeeringString(t, sch, field, prefix+"not-a-uuid", true)
					})
					t.Run("unknown", func(t *testing.T) {
						checkPeeringString(t, sch, field, protocore.Unknown, false)
					})
				})
			}
		})
	}
}

func TestAzurePeeringFieldsValidation(t *testing.T) {
	for name, sch := range peeringSchemas() {
		if !strings.HasPrefix(name, "azure") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			for _, field := range []string{"azure_subscription_id", "peer_azure_app_id", "peer_azure_tenant_id"} {
				t.Run(field, func(t *testing.T) {
					checkPeeringString(t, sch, field, validVPCUUID, false)
					checkPeeringString(t, sch, field, "", true)
					checkPeeringString(t, sch, field, strings.ToUpper(validVPCUUID), true)
					checkPeeringString(t, sch, field, protocore.Unknown, false)
				})
			}
			t.Run("VNet name", func(t *testing.T) {
				for _, value := range []string{"my-vnet", "a0", strings.Repeat("a", 64), "a.b_c-d"} {
					checkPeeringString(t, sch, "vnet_name", value, false)
				}
				for _, value := range []string{"My-Vnet", "a", strings.Repeat("a", 65), "-vnet", "vnet-"} {
					checkPeeringString(t, sch, "vnet_name", value, true)
				}
				checkPeeringString(t, sch, "vnet_name", protocore.Unknown, false)
			})
			t.Run("resource group", func(t *testing.T) {
				for _, value := range []string{"my-group", "a", strings.Repeat("a", 90), "group.(test)_1"} {
					checkPeeringString(t, sch, "peer_resource_group", value, false)
				}
				for _, value := range []string{"My-Group", "", strings.Repeat("a", 91), "group.", "group/name"} {
					checkPeeringString(t, sch, "peer_resource_group", value, true)
				}
				checkPeeringString(t, sch, "peer_resource_group", protocore.Unknown, false)
			})
		})
	}
}

func peeringSchemas() map[string]*protocore.Schema {
	return map[string]*protocore.Schema{
		"aws resource":      awsvpcpeeringconnectiontf.ResourceOptions.Resource.Schema,
		"aws data source":   awsvpcpeeringconnectiontf.DataSourceOptions.Resource.Schema,
		"azure resource":    azurevpcpeeringconnectiontf.ResourceOptions.Resource.Schema,
		"azure data source": azurevpcpeeringconnectiontf.DataSourceOptions.Resource.Schema,
		"gcp resource":      gcpvpcpeeringconnectiontf.ResourceOptions.Resource.Schema,
		"gcp data source":   gcpvpcpeeringconnectiontf.DataSourceOptions.Resource.Schema,
		"tgw resource":      transitgatewayvpcattachmenttf.ResourceOptions.Resource.Schema,
		"tgw data source":   transitgatewayvpcattachmenttf.DataSourceOptions.Resource.Schema,
	}
}

func checkPeeringString(t *testing.T, sch *protocore.Schema, field string, value any, wantError bool) {
	t.Helper()
	err := sch.Properties[field].Check(value)
	require.Equal(t, wantError, err != nil, "%s = %v: %v", field, value, err)
}
