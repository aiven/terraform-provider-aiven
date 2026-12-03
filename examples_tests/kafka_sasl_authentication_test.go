//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaSASLAuthenticationTestSuite struct {
	BaseTestSuite
}

func TestKafkaSASLAuthenticationTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaSASLAuthenticationTestSuite))
}

func (s *KafkaSASLAuthenticationTestSuite) TestKafkaSASLAuthentication() {
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka-sasl")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/kafka_sasl_authentication",
		Vars: map[string]interface{}{
			"aiven_token":        s.config.Token,
			"aiven_project":      s.config.Project,
			"kafka_service_name": kafkaServiceName,
		},
	})

	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	ctx := context.Background()
	kafka, err := s.client.Services.Get(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	s.Equal("kafka", kafka.Type)
	s.Equal("business-4", kafka.Plan)
	s.Equal("google-europe-west1", kafka.CloudName)

	authenticationMethods, ok := kafka.UserConfig["kafka_authentication_methods"].(map[string]interface{})
	s.True(ok)
	s.Equal(true, authenticationMethods["certificate"])
	s.Equal(true, authenticationMethods["sasl"])

	saslMechanisms, ok := kafka.UserConfig["kafka_sasl_mechanisms"].(map[string]interface{})
	s.True(ok)
	s.Equal(true, saslMechanisms["scram_sha_256"])

	s.NotEmpty(terraform.Output(s.T(), opts, "port_number_public_ca"))
}
