package kafkatopicrepository

import (
	"context"
	"errors"
	"fmt"
	"net/http"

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

	if deleted {
		if err := rep.waitForDeletion(ctx, project, service, req.TopicName); err != nil {
			rep.release(project, service, req.TopicName)
			return fmt.Errorf("waiting for topic %q to be deleted: %w", req.TopicName, err)
		}
	}

	// Keep the normal recovery path for an already applied POST.
	err = rep.client.ServiceKafkaTopicCreate(ctx, project, service, req)
	if err != nil && !avngen.IsAlreadyExists(err) {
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

// Check the specific topic before reusing its name. The list can be stale.
func (rep *repository) waitForDeletion(ctx context.Context, project, service, topic string) error {
	return retry.Do(func() error {
		_, err := rep.client.ServiceKafkaTopicGet(ctx, project, service, topic)
		switch {
		case avngen.IsNotFound(err):
			return nil
		case err == nil:
			return errors.New("topic still exists")
		}
		var apiErr avngen.Error
		if errors.As(err, &apiErr) {
			switch apiErr.Status {
			case http.StatusConflict, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
				return err
			}
		}
		return retry.Unrecoverable(err)
	}, retry.Context(ctx), retry.Attempts(0), retry.Delay(rep.v2ListRetryDelay),
		retry.DelayType(retry.FixedDelay), retry.LastErrorOnly(true), retry.WrapContextErrorWithLastError(true))
}
