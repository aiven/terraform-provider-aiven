//go:build all || examples

package examples

import (
	"context"
	"testing"
	"time"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type PostgresDebeziumKafkaTestSuite struct {
	BaseTestSuite
}

func TestPostgresDebeziumKafkaTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(PostgresDebeziumKafkaTestSuite))
}

func (s *PostgresDebeziumKafkaTestSuite) TestPostgresDebeziumKafka() {
	withPrefix := examplesRandPrefix()
	postgresServiceName := withPrefix("postgres")
	kafkaServiceName := withPrefix("kafka")
	kafkaConnectServiceName := withPrefix("kafka-connect")
	kafkaConnectorName := withPrefix("debezium")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/postgres/postgres_debezium_kafka",
		Vars: map[string]interface{}{
			"aiven_token":                s.config.Token,
			"project_name":               s.config.Project,
			"postgresql_service_name":    postgresServiceName,
			"kafka_service_name":         kafkaServiceName,
			"kafka_connect_service_name": kafkaConnectServiceName,
			"kafka_connector_name":       kafkaConnectorName,
		},
	})

	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	ctx := context.Background()

	for _, service := range []struct {
		name        string
		serviceType string
		plan        string
		cloud       string
	}{
		{postgresServiceName, "pg", "business-4", "azure-norway-east"},
		{kafkaServiceName, "kafka", "business-4", "google-europe-north1"},
		{kafkaConnectServiceName, "kafka_connect", "business-4", "google-europe-north1"},
	} {
		actual, err := s.client.Services.Get(ctx, s.config.Project, service.name)
		s.Require().NoError(err)
		s.Equal(service.serviceType, actual.Type)
		s.Equal(service.plan, actual.Plan)
		s.Equal(service.cloud, actual.CloudName)
	}

	integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)

	found := 0
	for _, integration := range integrations {
		if integration.IntegrationType == "kafka_connect" &&
			integration.DestinationService != nil &&
			*integration.DestinationService == kafkaConnectServiceName {
			found++
		}
	}
	s.Equal(1, found)

	connector, err := s.client.KafkaConnectors.GetByName(
		ctx, s.config.Project, kafkaConnectServiceName, kafkaConnectorName,
	)
	s.Require().NoError(err)
	s.Equal(kafkaConnectorName, connector.Name)
	s.Equal("io.debezium.connector.postgresql.PostgresConnector", connector.Config["connector.class"])

	var state string
	s.Require().Eventually(func() bool {
		status, err := s.client.KafkaConnectors.Status(
			ctx, s.config.Project, kafkaConnectServiceName, kafkaConnectorName,
		)
		if err != nil || status == nil {
			return false
		}
		state = status.Status.State
		return state == "RUNNING"
	}, 5*time.Minute, 10*time.Second)
	s.Equal("RUNNING", state)
}
