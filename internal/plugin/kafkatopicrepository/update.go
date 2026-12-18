package kafkatopicrepository

import (
	"context"

	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/avast/retry-go/v4"
)

// Update updates a topic. It retries a 409 until the ctx deadline, then returns the last 409 with the deadline error.
func (rep *repository) Update(ctx context.Context, project, service, topic string, req *kafkatopic.ServiceKafkaTopicUpdateIn) error {
	return retry.Do(
		func() error {
			return rep.client.ServiceKafkaTopicUpdate(ctx, project, service, topic, req)
		},
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(rep.conflictRetryDelay),
		retry.DelayType(retry.FixedDelay),
		retry.RetryIf(isConflict),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
	)
}
