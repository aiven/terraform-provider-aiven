package tf

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

func init() {
	// The generator currently treats an explicit minimum of zero as unset.
	ResourceOptions.Schema = func(ctx context.Context) schema.Schema {
		s := resourceSchema(ctx)
		attrs := s.Blocks["references"].(schema.SetNestedBlock).NestedObject.Attributes
		version := attrs["version"].(schema.Int64Attribute)
		version.Validators = append(version.Validators, int64validator.AtLeast(0))
		attrs["version"] = version
		return s
	}
}
