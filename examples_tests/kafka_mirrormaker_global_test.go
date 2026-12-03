//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaMirrorMakerGlobalTestSuite struct {
	BaseTestSuite
}

func TestKafkaMirrorMakerGlobalTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaMirrorMakerGlobalTestSuite))
}

func (s *KafkaMirrorMakerGlobalTestSuite) TestKafkaMirrorMakerGlobal() {
	withPrefix := examplesRandPrefix()
	sydneyKafkaServiceName := withPrefix("kafka-sydney")
	eastKafkaServiceName := withPrefix("kafka-east")
	westKafkaServiceName := withPrefix("kafka-west")
	kafkaTopicName := withPrefix("topic")
	mirrorMakerServiceName := withPrefix("mirrormaker")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/kafka_mirrormaker_global",
		Vars: map[string]interface{}{
			"aiven_api_token":           s.config.Token,
			"aiven_api_project":         s.config.Project,
			"kafka_syd_service_name":    sydneyKafkaServiceName,
			"kafka_useast_service_name": eastKafkaServiceName,
			"kafka_uswest_service_name": westKafkaServiceName,
			"kafka_topic_name":          kafkaTopicName,
			"mirrormaker_service_name":  mirrorMakerServiceName,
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
		{sydneyKafkaServiceName, "kafka", "business-4", "aws-ap-southeast-2"},
		{eastKafkaServiceName, "kafka", "business-4", "aws-us-east-1"},
		{westKafkaServiceName, "kafka", "business-4", "aws-us-west-1"},
		{mirrorMakerServiceName, "kafka_mirrormaker", "startup-4", "aws-ap-southeast-1"},
	} {
		actual, err := s.client.Services.Get(ctx, s.config.Project, service.name)
		s.Require().NoError(err)
		s.Equal(service.serviceType, actual.Type)
		s.Equal(service.plan, actual.Plan)
		s.Equal(service.cloud, actual.CloudName)
	}

	for _, kafkaServiceName := range []string{
		sydneyKafkaServiceName,
		eastKafkaServiceName,
		westKafkaServiceName,
	} {
		topic := s.waitForKafkaTopic(ctx, kafkaServiceName, kafkaTopicName)
		s.Equal(kafkaTopicName, topic.TopicName)
		s.Len(topic.Partitions, 3)
		s.Equal(2, topic.Replication)
		s.Equal("ACTIVE", topic.State)

		integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, kafkaServiceName)
		s.Require().NoError(err)
		found := 0
		for _, integration := range integrations {
			if integration.IntegrationType == "kafka_mirrormaker" &&
				integration.DestinationService != nil &&
				*integration.DestinationService == mirrorMakerServiceName {
				found++
			}
		}
		s.Equal(1, found)
	}

	for _, flow := range []struct {
		source string
		target string
	}{
		{sydneyKafkaServiceName, eastKafkaServiceName},
		{eastKafkaServiceName, westKafkaServiceName},
		{westKafkaServiceName, sydneyKafkaServiceName},
	} {
		actual, err := s.client.KafkaMirrorMakerReplicationFlow.Get(
			ctx, s.config.Project, mirrorMakerServiceName, flow.source, flow.target,
		)
		s.Require().NoError(err)
		s.True(actual.ReplicationFlow.Enabled)
		s.Equal(flow.source, actual.ReplicationFlow.SourceCluster)
		s.Equal(flow.target, actual.ReplicationFlow.TargetCluster)
		s.Equal([]string{".*"}, actual.ReplicationFlow.Topics)
	}
}
