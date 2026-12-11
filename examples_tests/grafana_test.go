//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type GrafanaTestSuite struct {
	BaseTestSuite
}

func TestGrafanaTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(GrafanaTestSuite))
}

func (s *GrafanaTestSuite) TestGrafana() {
	// Given
	grafanaServiceName := examplesRandPrefix()("grafana")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/grafana",
		Vars: map[string]interface{}{
			"aiven_token":          s.config.Token,
			"aiven_project":        s.config.Project,
			"grafana_service_name": grafanaServiceName,
		},
	})

	// When
	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	// Then
	grafana, err := s.client.Services.Get(context.Background(), s.config.Project, grafanaServiceName)
	s.Require().NoError(err)
	s.Equal("grafana", grafana.Type)
	s.Equal("startup-4", grafana.Plan)
	s.Equal("google-europe-west1", grafana.CloudName)
}
