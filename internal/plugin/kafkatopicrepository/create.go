package kafkatopicrepository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/avast/retry-go/v4"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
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

	// A plain create treats "already exists" as success: the client retries a 501.
	// A recreate can't, because the conflict may come from the old topic. It waits for the shared list
	// to drop the name before posting, then retries "already exists". After it, only a list started
	// after the POST confirms the topic. Any other error ends the loop.
	waiting := fmt.Errorf("waiting to recreate topic %q", req.TopicName)
	var firstPost time.Time
	err = retry.Do(
		func() error {
			if deleted {
				if err := rep.refreshList(ctx, project, service); err != nil {
					return err
				}
				rep.Lock()
				d, pending := rep.deleted[key]
				list := rep.listed[newKey(project, service)]
				listed := list.topics[req.TopicName]
				rep.Unlock()
				if pending && !d.unlisted {
					return fmt.Errorf("%w: previous topic still listed", waiting)
				}
				if listed && !firstPost.IsZero() && !list.started.Before(firstPost) {
					return nil
				}
			}
			if firstPost.IsZero() {
				firstPost = rep.now()
			}
			err := rep.client.ServiceKafkaTopicCreate(ctx, project, service, req)
			// Only "already exists" means a topic holds the name.
			// Other 409s are refusals that no retry fixes, e.g., a name reserved for internal use.
			if !protocore.IsAlreadyExists(err) {
				return err
			}
			if !deleted {
				return nil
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
	if err != nil {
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
