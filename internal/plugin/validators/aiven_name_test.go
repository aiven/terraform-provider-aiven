// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package validators

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestAivenName(t *testing.T) {
	t.Parallel()

	validate := func(value types.String) validator.StringResponse {
		req := validator.StringRequest{Path: path.Root("project"), ConfigValue: value}
		var rsp validator.StringResponse
		AivenName().ValidateString(t.Context(), req, &rsp)
		return rsp
	}
	for _, value := range []types.String{
		types.StringNull(), types.StringUnknown(), types.StringValue("a"), types.StringValue("My_project-2"),
	} {
		require.Empty(t, validate(value).Diagnostics, value.String())
	}
	for _, value := range []string{"", "bad name", "bad/name", "bad.name", "café"} {
		diags := validate(types.StringValue(value)).Diagnostics
		require.Len(t, diags.Errors(), 1, value)
		require.Contains(t, diags[0].Detail(), "ASCII letters, digits, hyphens and underscores")
	}
}
