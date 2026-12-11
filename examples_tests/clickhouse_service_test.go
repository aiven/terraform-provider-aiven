//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type ClickHouseServiceTestSuite struct {
	BaseTestSuite
}

func TestClickHouseServiceTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(ClickHouseServiceTestSuite))
}

func (s *ClickHouseServiceTestSuite) TestClickHouseService() {
	// Given
	clickhouseServiceName := examplesRandPrefix()("clickhouse")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/clickhouse/clickhouse_service",
		Vars: map[string]interface{}{
			"aiven_token":             s.config.Token,
			"aiven_project_name":      s.config.Project,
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
	s.Equal("google-europe-west1", clickhouse.CloudName)
}
