package kafkatopicrepository

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/avast/retry-go/v4"
)

// Create reserves a free name before posting to Kafka.
func (rep *repository) Create(ctx context.Context, project, service string, req *kafkatopic.ServiceKafkaTopicCreateIn) error {
	key := newKey(project, service, req.TopicName)
	rep.Lock()
	_, deleted := rep.deleted[key]
	rep.Unlock()

	err := rep.exists(ctx, project, service, req.TopicName, true)
	if err == nil {
		return errAlreadyExists
	}

	// If this is not errNotFound, then something happened
	if !errors.Is(err, errNotFound) {
		return err
	}

	// The client retries a 501, so "already exists" usually answers our own applied POST.
	// After our Delete, it's the old topic that is still being deleted: retries until it's gone.
	err = retry.Do(
		func() error {
			return rep.client.ServiceKafkaTopicCreate(ctx, project, service, req)
		},
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(rep.conflictRetryDelay),
		retry.DelayType(retry.FixedDelay),
		retry.RetryIf(func(err error) bool { return deleted && avngen.IsAlreadyExists(err) }),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
	)
	if err != nil && (deleted || !avngen.IsAlreadyExists(err)) {
		rep.release(project, service, req.TopicName)
		return fmt.Errorf("topic create error: %w", err)
	}

	// listLag counts from when the topic exists: the create call may retry for a while
	rep.Lock()
	defer rep.Unlock()
	if _, ok := rep.created[key]; ok {
		rep.created[key] = rep.now()
	}
	return nil
}
