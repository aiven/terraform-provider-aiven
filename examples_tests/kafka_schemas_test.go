//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaSchemasTestSuite struct {
	BaseTestSuite
}

func TestKafkaSchemasTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaSchemasTestSuite))
}

func (s *KafkaSchemasTestSuite) TestKafkaSchemas() {
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka-schemas")
	kafkaTopicName := withPrefix("topic")
	schemaOneSubjectName := withPrefix("schema-inline")
	schemaTwoSubjectName := withPrefix("schema-external")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/kafka_schemas",
		Vars: map[string]interface{}{
			"aiven_token":                 s.config.Token,
			"aiven_project":               s.config.Project,
			"kafka_service_name":          kafkaServiceName,
			"kafka_topic_name":            kafkaTopicName,
			"kafka_schema_1_subject_name": schemaOneSubjectName,
			"kafka_schema_2_subject_name": schemaTwoSubjectName,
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

	topic := s.waitForKafkaTopic(ctx, kafkaServiceName, kafkaTopicName)
	s.Equal(kafkaTopicName, topic.TopicName)
	s.Len(topic.Partitions, 3)
	s.Equal(2, topic.Replication)
	s.Equal("ACTIVE", topic.State)

	config, err := s.client.KafkaGlobalSchemaConfig.Get(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	s.Equal("BACKWARD", config.CompatibilityLevel)

	subjects, err := s.client.KafkaSubjectSchemas.List(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	s.ElementsMatch([]string{schemaOneSubjectName, schemaTwoSubjectName}, subjects.Subjects)

	for _, subjectName := range []string{schemaOneSubjectName, schemaTwoSubjectName} {
		schema, err := s.client.KafkaSubjectSchemas.Get(ctx, s.config.Project, kafkaServiceName, subjectName, 1)
		s.Require().NoError(err)
		s.Equal(subjectName, schema.Version.Subject)
		s.Equal(1, schema.Version.Version)
		s.NotEmpty(schema.Version.Schema)
	}
}
