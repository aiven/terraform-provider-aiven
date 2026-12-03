//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type ClickHouseCredentialsTestSuite struct {
	BaseTestSuite
}

func TestClickHouseCredentialsTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(ClickHouseCredentialsTestSuite))
}

func (s *ClickHouseCredentialsTestSuite) TestClickHouseCredentials() {
	// Given
	withPrefix := examplesRandPrefix()
	clickhouseServiceName := withPrefix("clickhouse")
	endpointTypes := map[string]string{
		withPrefix("ch-endpoint"):       "external_clickhouse",
		withPrefix("mysql-endpoint"):    "external_mysql",
		withPrefix("postgres-endpoint"): "external_postgresql",
		withPrefix("s3-endpoint"):       "external_aws_s3",
	}
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/clickhouse/clickhouse_integrations/credentials",
		Vars: map[string]interface{}{
			"aiven_token":                       s.config.Token,
			"aiven_project_name":                s.config.Project,
			"clickhouse_service_name":           clickhouseServiceName,
			"external_clickhouse_service_name":  withPrefix("external-clickhouse"),
			"external_mysql_service_name":       withPrefix("mysql"),
			"external_postgres_service_name":    withPrefix("postgres"),
			"external_clickhouse_endpoint_name": withPrefix("ch-endpoint"),
			"external_mysql_endpoint_name":      withPrefix("mysql-endpoint"),
			"external_postgres_endpoint_name":   withPrefix("postgres-endpoint"),
			"s3_endpoint_name":                  withPrefix("s3-endpoint"),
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
	s.Equal("google-europe-west1", clickhouse.CloudName)

	endpoints, err := s.client.ServiceIntegrationEndpoints.List(ctx, s.config.Project)
	s.Require().NoError(err)

	endpointIDs := make(map[string]struct{})
	for _, endpoint := range endpoints {
		if endpointType, ok := endpointTypes[endpoint.EndpointName]; ok && endpoint.EndpointType == endpointType {
			endpointIDs[endpoint.EndpointID] = struct{}{}
		}
	}
	s.Len(endpointIDs, len(endpointTypes))

	integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, clickhouseServiceName)
	s.Require().NoError(err)

	found := make(map[string]struct{})
	for _, integration := range integrations {
		if integration.IntegrationType != "clickhouse_credentials" || integration.SourceEndpointID == nil {
			continue
		}
		if _, ok := endpointIDs[*integration.SourceEndpointID]; ok {
			found[*integration.SourceEndpointID] = struct{}{}
		}
	}
	s.Len(found, len(endpointTypes))
}
