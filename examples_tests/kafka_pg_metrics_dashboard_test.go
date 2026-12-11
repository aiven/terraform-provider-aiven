//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaPGMetricsDashboardTestSuite struct {
	BaseTestSuite
}

func TestKafkaPGMetricsDashboardTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaPGMetricsDashboardTestSuite))
}

func (s *KafkaPGMetricsDashboardTestSuite) TestKafkaPGMetricsDashboard() {
	// Given
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka")
	postgresServiceName := withPrefix("postgres")
	grafanaServiceName := withPrefix("grafana")
	thanosServiceName := withPrefix("thanos")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/integrations/kafka_pg_metrics_dashboard",
		Vars: map[string]interface{}{
			"aiven_token":            s.config.Token,
			"aiven_project_name":     s.config.Project,
			"kafka_service_name":     kafkaServiceName,
			"kafka_topic_name":       withPrefix("topic"),
			"kafka_username":         withPrefix("kafka-user"),
			"postgres_service_name":  postgresServiceName,
			"postgres_database_name": withPrefix("database"),
			"postgres_username":      withPrefix("postgres-user"),
			"postgres_pool_name":     withPrefix("pool"),
			"grafana_service_name":   grafanaServiceName,
			"thanos_service_name":    thanosServiceName,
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
	s.Equal("business-4", kafka.Plan)
	s.Equal("google-europe-west1", kafka.CloudName)

	postgres, err := s.client.Services.Get(ctx, s.config.Project, postgresServiceName)
	s.Require().NoError(err)
	s.Equal("pg", postgres.Type)
	s.Equal("business-4", postgres.Plan)
	s.Equal("google-europe-west1", postgres.CloudName)

	grafana, err := s.client.Services.Get(ctx, s.config.Project, grafanaServiceName)
	s.Require().NoError(err)
	s.Equal("grafana", grafana.Type)
	s.Equal("startup-4", grafana.Plan)
	s.Equal("google-europe-west1", grafana.CloudName)

	thanos, err := s.client.Services.Get(ctx, s.config.Project, thanosServiceName)
	s.Require().NoError(err)
	s.Equal("thanos", thanos.Type)
	s.Equal("startup-8", thanos.Plan)
	s.Equal("google-europe-west1", thanos.CloudName)

	kafkaIntegrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	foundKafkaMetrics := 0
	for _, integration := range kafkaIntegrations {
		if integration.IntegrationType == "metrics" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == thanosServiceName {
			foundKafkaMetrics++
		}
	}
	s.Equal(1, foundKafkaMetrics)

	postgresIntegrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, postgresServiceName)
	s.Require().NoError(err)
	foundPostgresMetrics := 0
	for _, integration := range postgresIntegrations {
		if integration.IntegrationType == "metrics" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == thanosServiceName {
			foundPostgresMetrics++
		}
	}
	s.Equal(1, foundPostgresMetrics)

	grafanaIntegrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, grafanaServiceName)
	s.Require().NoError(err)
	foundDashboard := 0
	for _, integration := range grafanaIntegrations {
		if integration.IntegrationType == "dashboard" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == thanosServiceName {
			foundDashboard++
		}
	}
	s.Equal(1, foundDashboard)
}
