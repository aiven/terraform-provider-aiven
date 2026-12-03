//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaTieredStorageTestSuite struct {
	BaseTestSuite
}

func TestKafkaTieredStorageTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaTieredStorageTestSuite))
}

func (s *KafkaTieredStorageTestSuite) TestKafkaTieredStorage() {
	withPrefix := examplesRandPrefix()
	kafkaServiceName := withPrefix("kafka-tiered")
	kafkaTopicName := withPrefix("topic")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/kafka_tiered_storage",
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
	s.Equal("google-europe-west1", kafka.CloudName)
	tieredStorage, ok := kafka.UserConfig["tiered_storage"].(map[string]interface{})
	s.True(ok)
	s.Equal(true, tieredStorage["enabled"])

	topic := s.waitForKafkaTopic(ctx, kafkaServiceName, kafkaTopicName)
	s.Equal(kafkaTopicName, topic.TopicName)
	s.Len(topic.Partitions, 3)
	s.Equal(2, topic.Replication)
	s.Equal("ACTIVE", topic.State)
	s.NotNil(topic.Config.RemoteStorageEnable)
	s.True(topic.Config.RemoteStorageEnable.Value)
	s.NotNil(topic.Config.LocalRetentionMs)
	s.Equal(int64(300000), topic.Config.LocalRetentionMs.Value)
	s.NotNil(topic.Config.SegmentBytes)
	s.Equal(int64(10485760), topic.Config.SegmentBytes.Value)
}
