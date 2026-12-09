package terraform

import (
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// ProtoCoreResource returns the ProtoCore resource behind a resource from NewResource.
func ProtoCoreResource(r resource.Resource) *protocore.Resource {
	return r.(*resourceAdapter).resource.Resource
}
