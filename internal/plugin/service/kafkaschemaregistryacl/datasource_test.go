package kafkaschemaregistryacl_test

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
)

// TestDataSourceConfigValidation checks the lookup validators of the
// `aiven_kafka_schema_registry_acl` datasource against the noop provider.
func TestDataSourceConfigValidation(t *testing.T) {
	t.Parallel()

	exactlyOneOf := regexp.MustCompile(
		`(?s)Exactly one of these attributes must be configured:\s+\[acl_id,permission\]`,
	)
	requiredTogether := regexp.MustCompile(
		`(?s)These attributes must be configured together:\s+\[permission,resource,username\]`,
	)

	tests := []struct {
		name        string
		config      string
		expectError *regexp.Regexp
	}{
		{
			name: "neither",
			config: `data "aiven_kafka_schema_registry_acl" "x" {
  project      = "my-project"
  service_name = "my-service"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "both",
			config: `data "aiven_kafka_schema_registry_acl" "x" {
  project      = "my-project"
  service_name = "my-service"
  acl_id       = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  permission   = "schema_registry_read"
  resource     = "my-resource"
  username     = "myuser"
}`,
			expectError: exactlyOneOf,
		},
		{
			name: "by_acl_id",
			config: `data "aiven_kafka_schema_registry_acl" "x" {
  project      = "my-project"
  service_name = "my-service"
  acl_id       = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "by_permission",
			config: `data "aiven_kafka_schema_registry_acl" "x" {
  project      = "my-project"
  service_name = "my-service"
  permission   = "schema_registry_read"
  resource     = "my-resource"
  username     = "myuser"
}`,
			expectError: acc.ErrNoopErrorRegex,
		},
		{
			name: "partial_lookup",
			config: `data "aiven_kafka_schema_registry_acl" "x" {
  project      = "my-project"
  service_name = "my-service"
  permission   = "schema_registry_read"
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
