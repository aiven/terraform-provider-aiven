//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type PostgresForkTestSuite struct {
	BaseTestSuite
}

func TestPostgresForkTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(PostgresForkTestSuite))
}

func (s *PostgresForkTestSuite) TestPostgresFork() {
	withPrefix := examplesRandPrefix()
	sourceServiceName := withPrefix("pg-source")
	forkServiceName := withPrefix("pg-fork")
	forkCloudName := "aws-eu-central-1"
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/postgres/postgres_fork",
		Vars: map[string]interface{}{
			"aiven_token":        s.config.Token,
			"aiven_project":      s.config.Project,
			"source_pg_name":     sourceServiceName,
			"pg_fork_name":       forkServiceName,
			"pg_fork_cloud_name": forkCloudName,
		},
	})

	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	ctx := context.Background()

	source, err := s.client.Services.Get(ctx, s.config.Project, sourceServiceName)
	s.Require().NoError(err)
	s.Equal("pg", source.Type)
	s.Equal("startup-8", source.Plan)
	s.Equal("google-europe-west1", source.CloudName)

	fork, err := s.client.Services.Get(ctx, s.config.Project, forkServiceName)
	s.Require().NoError(err)
	s.Equal("pg", fork.Type)
	s.Equal("startup-8", fork.Plan)
	s.Equal(forkCloudName, fork.CloudName)
	s.Equal(sourceServiceName, fork.UserConfig["service_to_fork_from"])
}
