//go:build all || examples

package examples

import (
	"context"
	"testing"

	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/suite"
)

type KafkaMirrorMakerTestSuite struct {
	BaseTestSuite
}

func TestKafkaMirrorMakerTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(KafkaMirrorMakerTestSuite))
}

func (s *KafkaMirrorMakerTestSuite) TestKafkaMirrorMaker() {
	withPrefix := examplesRandPrefix()
	sourceServiceName := withPrefix("kafka-source")
	sourceTopicName := withPrefix("topic-source")
	targetServiceName := withPrefix("kafka-target")
	targetTopicName := withPrefix("topic-target")
	mirrorMakerServiceName := withPrefix("mirrormaker")
	opts := s.withDefaults(&terraform.Options{
		TerraformDir: "../examples/kafka/kafka_mirrormaker",
		Vars: map[string]interface{}{
			"aiven_token":               s.config.Token,
			"aiven_project":             s.config.Project,
			"source_kafka_service_name": sourceServiceName,
			"source_kafka_topic_name":   sourceTopicName,
			"target_kafka_service_name": targetServiceName,
			"target_kafka_topic_name":   targetTopicName,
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
	}{
		{sourceServiceName, "kafka", "business-4"},
		{targetServiceName, "kafka", "business-4"},
		{mirrorMakerServiceName, "kafka_mirrormaker", "startup-4"},
	} {
		actual, err := s.client.Services.Get(ctx, s.config.Project, service.name)
		s.Require().NoError(err)
		s.Equal(service.serviceType, actual.Type)
		s.Equal(service.plan, actual.Plan)
		s.Equal("google-europe-west1", actual.CloudName)
	}

	for _, topic := range []struct {
		serviceName string
		topicName   string
	}{
		{sourceServiceName, sourceTopicName},
		{targetServiceName, targetTopicName},
	} {
		actual := s.waitForKafkaTopic(ctx, topic.serviceName, topic.topicName)
		s.Equal(topic.topicName, actual.TopicName)
		s.Len(actual.Partitions, 3)
		s.Equal(2, actual.Replication)
		s.Equal("ACTIVE", actual.State)
	}

	for _, sourceServiceName := range []string{sourceServiceName, targetServiceName} {
		integrations, err := s.client.ServiceIntegrations.List(ctx, s.config.Project, sourceServiceName)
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

	flow, err := s.client.KafkaMirrorMakerReplicationFlow.Get(
		ctx, s.config.Project, mirrorMakerServiceName, sourceServiceName, targetServiceName,
	)
	s.Require().NoError(err)
	s.True(flow.ReplicationFlow.Enabled)
	s.Equal(sourceServiceName, flow.ReplicationFlow.SourceCluster)
	s.Equal(targetServiceName, flow.ReplicationFlow.TargetCluster)
	s.Equal([]string{".*"}, flow.ReplicationFlow.Topics)
}
