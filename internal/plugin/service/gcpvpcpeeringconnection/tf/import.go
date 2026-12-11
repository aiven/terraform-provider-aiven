package tf

import vpctf "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc/tf"

func init() {
	ResourceOptions.ImportState = vpctf.ImportProjectPeering("gcp_project_id", "peer_vpc")
}
