//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type ClickHouseGrantsTestSuite struct {
	BaseTestSuite
}

func TestClickHouseGrantsTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(ClickHouseGrantsTestSuite))
}

func (s *ClickHouseGrantsTestSuite) TestClickHouseGrants() {
	// Given
	clickhouseServiceName := examplesRandPrefix()("clickhouse")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/clickhouse/grants",
		Vars: map[string]interface{}{
			"aiven_token":             s.config.Token,
			"aiven_project":           s.config.Project,
			"clickhouse_service_name": clickhouseServiceName,
		},
	})

	// When
	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	// Then
	clickhouse, err := s.client.Services.Get(context.Background(), s.config.Project, clickhouseServiceName)
	s.Require().NoError(err)
	s.Equal("clickhouse", clickhouse.Type)
	s.Equal("startup-16", clickhouse.Plan)
	s.Equal("google-europe-north1", clickhouse.CloudName)
	s.ElementsMatch([]string{"dba", "readonly"}, terraform.OutputList(s.T(), opts, "created_roles"))
	s.ElementsMatch(
		[]string{"main_db", "test_db", "staging_db"},
		terraform.OutputList(s.T(), opts, "created_databases"),
	)
}
