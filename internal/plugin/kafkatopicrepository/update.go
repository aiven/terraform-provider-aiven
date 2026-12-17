package kafkatopicrepository

import (
	"context"
	"errors"
	"net/http"
	"strings"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/avast/retry-go/v4"
)

// Update retries while the topic is synchronizing or partitions are being
// reassigned. A queued deletion or a reserved topic needs caller action.
func (rep *repository) Update(ctx context.Context, project, service, topic string, req *kafkatopic.ServiceKafkaTopicUpdateIn) error {
	return retry.Do(
		func() error {
			return rep.client.ServiceKafkaTopicUpdate(ctx, project, service, topic, req)
		},
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(rep.updateRetryDelay),
		retry.DelayType(retry.FixedDelay),
		retry.RetryIf(retryTopicUpdate),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
	)
}

func retryTopicUpdate(err error) bool {
	var apiErr avngen.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict {
		return false
	}
	details, _ := apiErr.Errors.([]any)
	for _, item := range details {
		detail, _ := item.(map[string]any)
		if code, _ := detail["error_code"].(string); code != "" {
			return code == "kafka_topic_not_synchronized" || code == "kafka_partition_reassignment_in_progress"
		}
	}
	// Fall back to the message only when a structured error code is absent.
	return apiErr.Message == "Topic is not yet available" ||
		strings.Contains(apiErr.Message, "reassignment is in progress")
}
