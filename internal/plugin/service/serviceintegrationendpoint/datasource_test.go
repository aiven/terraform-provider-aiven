package serviceintegrationendpoint_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
)

// TestDataSourceConfigValidation checks the lookup validators of the
// `aiven_service_integration_endpoint` datasource against the noop provider.
func TestDataSourceConfigValidation(t *testing.T) {
	t.Parallel()

	exactlyOneOf := regexp.MustCompile(
		`(?s)Exactly one of these attributes must be configured:\s+\[endpoint_id,endpoint_name\]`,
	)

	tests := []struct {
		name        string
		config      string
		expectError *regexp.Regexp
	}{
		{
			name: "neither",
			config: `data "aiven_service_integration_endpoint" "x" {
  project = "my-project"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "both",
			config: `data "aiven_service_integration_endpoint" "x" {
  project       = "my-project"
  endpoint_id   = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  endpoint_name = "my-endpoint"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "by_endpoint_id",
			config: `data "aiven_service_integration_endpoint" "x" {
  project     = "my-project"
  endpoint_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "by_endpoint_name",
			config: `data "aiven_service_integration_endpoint" "x" {
  project       = "my-project"
  endpoint_name = "my-endpoint"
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
