package tf

import vpctf "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc/tf"

func init() {
	ResourceOptions.ImportState = vpctf.ImportProjectPeering("azure_subscription_id", "vnet_name")
}
