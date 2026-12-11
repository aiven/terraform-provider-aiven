//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type DatadogTestSuite struct {
	BaseTestSuite
}

func TestDatadogTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(DatadogTestSuite))
}

func (s *DatadogTestSuite) TestDatadog() {
	// Given
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka")
	datadogEndpointName := withPrefix("datadog")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/datadog",
		Vars: map[string]interface{}{
			"aiven_api_token":       s.config.Token,
			"aiven_project_name":    s.config.Project,
			"datadog_endpoint_name": datadogEndpointName,
			"datadog_api_key":       "0123456789abcdef0123456789abcdef",
			"datadog_site":          "datadoghq.eu",
			"kafka_service_name":    kafkaServiceName,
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

	endpoints, err := s.client.ServiceIntegrationEndpoints.List(ctx, s.config.Project)
	s.Require().NoError(err)

	endpointID := ""
	foundEndpoints := 0
	for _, endpoint := range endpoints {
		if endpoint.EndpointType == "datadog" && endpoint.EndpointName == datadogEndpointName {
			endpointID = endpoint.EndpointID
			foundEndpoints++
		}
	}
	s.Equal(1, foundEndpoints)

	integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)

	foundIntegrations := 0
	for _, integration := range integrations {
		if integration.IntegrationType == "datadog" &&
			integration.DestinationEndpointID != nil &&
			*integration.DestinationEndpointID == endpointID {
			foundIntegrations++
		}
	}
	s.Equal(1, foundIntegrations)
}
