package organizationusergroup_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
)

// TestDataSourceConfigValidation checks the lookup validators of the
// `aiven_organization_user_group` datasource against the noop provider.
func TestDataSourceConfigValidation(t *testing.T) {
	t.Parallel()

	exactlyOneOf := regexp.MustCompile(
		`(?s)Exactly one of these attributes must be configured:\s+\[group_id,name\]`,
	)

	tests := []struct {
		name        string
		config      string
		expectError *regexp.Regexp
	}{
		{
			name: "neither",
			config: `data "aiven_organization_user_group" "x" {
  organization_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "both",
			config: `data "aiven_organization_user_group" "x" {
  organization_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  group_id        = "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"
  name            = "my-group"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "by_group_id",
			config: `data "aiven_organization_user_group" "x" {
  organization_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  group_id        = "2b3c4d5e-6f7a-4b8c-9d0e-1f2a3b4c5d6e"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "by_name",
			config: `data "aiven_organization_user_group" "x" {
  organization_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  name            = "my-group"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acc.NoopProviderServer(),
				Steps: []resource.TestStep{{
					PlanOnly:    true,
					Config:      tc.config,
					ExpectError: tc.expectError,
				}},
			})
		})
	}
}
