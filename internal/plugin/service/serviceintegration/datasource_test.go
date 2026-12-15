package serviceintegration_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
)

// TestDataSourceConfigValidation checks the lookup validators of the
// `aiven_service_integration` datasource against the noop provider.
func TestDataSourceConfigValidation(t *testing.T) {
	t.Parallel()

	exactlyOneOf := regexp.MustCompile(
		`(?s)Exactly one of these attributes must be configured:\s+\[integration_id,destination_service_name\]`,
	)
	requiredTogether := regexp.MustCompile(
		`(?s)These attributes must be configured together:\s+\[destination_service_name,integration_type,source_service_name\]`,
	)

	tests := []struct {
		name        string
		config      string
		expectError *regexp.Regexp
	}{
		{
			name: "neither",
			config: `data "aiven_service_integration" "x" {
  project = "my-project"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "both",
			config: `data "aiven_service_integration" "x" {
  project                  = "my-project"
  integration_id           = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  destination_service_name = "dest-service"
  integration_type         = "metrics"
  source_service_name      = "source-service"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "by_integration_id",
			config: `data "aiven_service_integration" "x" {
  project        = "my-project"
  integration_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "by_destination_service_name",
			config: `data "aiven_service_integration" "x" {
  project                  = "my-project"
  destination_service_name = "dest-service"
  integration_type         = "metrics"
  source_service_name      = "source-service"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "partial_lookup",
			config: `data "aiven_service_integration" "x" {
  project                  = "my-project"
  destination_service_name = "dest-service"
}`,
			expectError: requiredTogether,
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
