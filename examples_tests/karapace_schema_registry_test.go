//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KarapaceSchemaRegistryTestSuite struct {
	BaseTestSuite
}

func TestKarapaceSchemaRegistryTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KarapaceSchemaRegistryTestSuite))
}

func (s *KarapaceSchemaRegistryTestSuite) TestKarapaceSchemaRegistry() {
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka-karapace")
	kafkaTopicName := withPrefix("topic")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/karapace_schema_registry",
		Vars: map[string]interface{}{
			"aiven_token":        s.config.Token,
			"aiven_project":      s.config.Project,
			"kafka_service_name": kafkaServiceName,
			"kafka_topic_name":   kafkaTopicName,
		},
	})

	defer terraform.Destroy(s.T(), opts)
	terraform.InitAndApply(s.T(), opts)

	ctx := context.Background()
	kafka, err := s.client.Services.Get(ctx, s.config.Project, kafkaServiceName)
	s.Require().NoError(err)
	s.Equal("kafka", kafka.Type)
	s.Equal("business-4", kafka.Plan)
	s.Equal("google-northamerica-northeast1", kafka.CloudName)
	s.Equal(true, kafka.UserConfig["schema_registry"])
	s.Equal(true, kafka.UserConfig["kafka_rest"])

	topic := s.waitForKafkaTopic(ctx, kafkaServiceName, kafkaTopicName)
	s.Equal(kafkaTopicName, topic.TopicName)
	s.Len(topic.Partitions, 3)
	s.Equal(2, topic.Replication)
	s.Equal("ACTIVE", topic.State)
}
