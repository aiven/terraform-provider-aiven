package kafkatopicrepository

import (
	"context"
	"errors"
	"fmt"
	"time"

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
		err = rep.recreate(ctx, project, service, req)
	} else {
		err = rep.client.ServiceKafkaTopicCreate(ctx, project, service, req)
		// A retry can find the topic the first POST created.
		if avngen.IsAlreadyExists(err) {
			err = nil
		}
	}
	if err != nil {
		rep.release(project, service, req.TopicName)
		return fmt.Errorf("topic create error: %w", err)
	}

	// listLag counts from when the topic exists: the create call may retry for a while
	rep.Lock()
	defer rep.Unlock()
	if _, ok := rep.created[key]; ok {
		rep.created[key] = rep.now()
		delete(rep.deleted, key)
	}
	return nil
}

// A conflict can come from the old topic or from our own retried POST.
// Wait for the shared list to drop the old name before posting. After a
// conflict, only a list taken after the POST can confirm it reappeared.
func (rep *repository) recreate(ctx context.Context, project, service string, req *kafkatopic.ServiceKafkaTopicCreateIn) error {
	waiting := fmt.Errorf("waiting to recreate topic %q", req.TopicName)
	var firstPost time.Time
	return retry.Do(
		func() error {
			if err := rep.refreshList(ctx, project, service); err != nil {
				return err
			}
			rep.Lock()
			d, deleted := rep.deleted[newKey(project, service, req.TopicName)]
			list := rep.listed[newKey(project, service)]
			listed := list.topics[req.TopicName]
			rep.Unlock()

			if deleted && !d.unlisted {
				return fmt.Errorf("%w: previous topic still listed", waiting)
			}
			if listed && !firstPost.IsZero() && !list.started.Before(firstPost) {
				return nil
			}
			if firstPost.IsZero() {
				firstPost = rep.now()
			}
			err := rep.client.ServiceKafkaTopicCreate(ctx, project, service, req)
			if !avngen.IsAlreadyExists(err) {
				return err
			}
			// Keep the message on timeout. Wrapping the 409 would let the
			// lifecycle adopt the old topic after a failed create.
			return fmt.Errorf("%w: %s", waiting, err.Error())
		},
		retry.Context(ctx),
		retry.Attempts(0),
		retry.Delay(rep.conflictRetryDelay),
		retry.DelayType(retry.FixedDelay),
		retry.RetryIf(func(err error) bool { return errors.Is(err, waiting) }),
		retry.LastErrorOnly(true),
		retry.WrapContextErrorWithLastError(true),
	)
}
