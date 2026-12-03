//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type ClickHousePostgresSourceTestSuite struct {
	BaseTestSuite
}

func TestClickHousePostgresSourceTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(ClickHousePostgresSourceTestSuite))
}

func (s *ClickHousePostgresSourceTestSuite) TestClickHousePostgresSource() {
	// Given
	withPrefix := examplesRandPrefix()
	clickhouseServiceName := withPrefix("clickhouse")
	postgresServiceName := withPrefix("postgres")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/clickhouse/clickhouse_integrations/postgres_source",
		Vars: map[string]interface{}{
			"aiven_api_token":         s.config.Token,
			"aiven_project":           s.config.Project,
			"clickhouse_service_name": clickhouseServiceName,
			"postgres_service_name":   postgresServiceName,
		},
	})

	// When
	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	// Then
	ctx := context.Background()

	clickhouse, err := s.client.Services.Get(ctx, s.config.Project, clickhouseServiceName)
	s.Require().NoError(err)
	s.Equal("clickhouse", clickhouse.Type)
	s.Equal("startup-16", clickhouse.Plan)
	s.Equal("google-us-east4", clickhouse.CloudName)

	postgres, err := s.client.Services.Get(ctx, s.config.Project, postgresServiceName)
	s.Require().NoError(err)
	s.Equal("pg", postgres.Type)
	s.Equal("business-8", postgres.Plan)
	s.Equal("google-us-east4", postgres.CloudName)

	integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, postgresServiceName)
	s.Require().NoError(err)

	found := 0
	for _, integration := range integrations {
		if integration.IntegrationType == "clickhouse_postgresql" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == clickhouseServiceName {
			found++
		}
	}
	s.Equal(1, found)
}
