//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaPGGrafanaTestSuite struct {
	BaseTestSuite
}

func TestKafkaPGGrafanaTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaPGGrafanaTestSuite))
}

func (s *KafkaPGGrafanaTestSuite) TestKafkaPGGrafana() {
	// Given
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka")
	postgresServiceName := withPrefix("postgres")
	grafanaServiceName := withPrefix("grafana")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/integrations/kafka_pg_grafana",
		Vars: map[string]interface{}{
			"aiven_token":           s.config.Token,
			"aiven_project_name":    s.config.Project,
			"kafka_service_name":    kafkaServiceName,
			"postgres_service_name": postgresServiceName,
			"grafana_service_name":  grafanaServiceName,
		},
	})

	// When
	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	// Then
	ctx := context.Background()

	kafka, err := s.client.Services.Get(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	s.Equal("kafka", kafka.Type)
	s.Equal("startup-4", kafka.Plan)
	s.Equal("aws-eu-west-2", kafka.CloudName)

	postgres, err := s.client.Services.Get(ctx, s.config.Project, postgresServiceName)
	s.Require().NoError(err)
	s.Equal("pg", postgres.Type)
	s.Equal("startup-4", postgres.Plan)
	s.Equal("aws-eu-west-2", postgres.CloudName)

	grafana, err := s.client.Services.Get(ctx, s.config.Project, grafanaServiceName)
	s.Require().NoError(err)
	s.Equal("grafana", grafana.Type)
	s.Equal("startup-4", grafana.Plan)
	s.Equal("aws-eu-west-2", grafana.CloudName)

	kafkaIntegrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	foundMetrics := 0
	for _, integration := range kafkaIntegrations {
		if integration.IntegrationType == "metrics" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == postgresServiceName {
			foundMetrics++
		}
	}
	s.Equal(1, foundMetrics)

	grafanaIntegrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, grafanaServiceName)
	s.Require().NoError(err)
	foundDashboard := 0
	for _, integration := range grafanaIntegrations {
		if integration.IntegrationType == "dashboard" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == postgresServiceName {
			foundDashboard++
		}
	}
	s.Equal(1, foundDashboard)
}
