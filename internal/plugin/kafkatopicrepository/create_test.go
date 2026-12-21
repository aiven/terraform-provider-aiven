package kafkatopicrepository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCreateConflict tests that one goroutine out of 100 creates the topic, while others get errAlreadyExists
func TestCreateConflict(t *testing.T) {
	client := &fakeTopicClient{}
	rep := newRepository(client)
	ctx := context.Background()

	var conflictErr int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
			if errors.Is(err, errAlreadyExists) {
				atomic.AddInt32(&conflictErr, 1)
			}
		})
	}
	wg.Wait()
	assert.EqualValues(t, 99, conflictErr)
	assert.EqualValues(t, 1, client.createCalled)
	assert.EqualValues(t, 1, client.v1ListCalled)
	assert.EqualValues(t, 0, client.v2ListCalled)

	ok, err := rep.Exists(ctx, "a", "b", "c")
	require.NoError(t, err)
	assert.True(t, ok)
}

// TestCreateRecreateMissing must recreate missing topic
// When Kafka is off, it looses all topics. We recreate them instead of making user clear the state
func TestCreateRecreateMissing(t *testing.T) {
	client := &fakeTopicClient{storage: map[string]kafkatopic.TopicOut{}}
	rep := newRepository(client)
	ctx := context.Background()

	// Creates topic
	err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
	require.NoError(t, err)
	assert.EqualValues(t, 1, client.createCalled)
	assert.EqualValues(t, 1, client.v1ListCalled)

	// The list returns the topic, then Kafka loses it
	client.putTopic("a/b/c", kafkatopic.TopicOut{TopicName: "c"})
	forceRelist(t, rep, "a", "b")
	client.deleteTopic("a/b/c")
	forceRelist(t, rep, "a", "b")

	ok, err := rep.Exists(ctx, "a", "b", "c")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.EqualValues(t, 3, atomic.LoadInt32(&client.v1ListCalled)) // initial list, two relists

	// Recreates topic
	err = rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
	require.NoError(t, err)
	assert.EqualValues(t, 2, atomic.LoadInt32(&client.createCalled))
	assert.EqualValues(t, 3, atomic.LoadInt32(&client.v1ListCalled))
	assert.EqualValues(t, 0, client.v2ListCalled)

	ok, err = rep.Exists(ctx, "a", "b", "c")
	require.NoError(t, err)
	assert.True(t, ok)
}

// The client can return "already exists" after retrying a POST that succeeded.
// Only retry Create if the topic hasn't reappeared in the list.
func TestRecreateAfterRetriedPOST(t *testing.T) {
	setup := func(t *testing.T) (context.Context, *repository, *fakeTopicClient) {
		t.Helper()
		rep, client := newCachedTopicRepository(t, "c")
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		t.Cleanup(cancel)
		require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
		client.deleteTopic("a/b/c")
		client.createErr = []error{avngen.Error{Status: 409, Message: "already exists"}}
		return ctx, rep, client
	}

	t.Run("topic reappears after conflict", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, rep, client := setup(t)
			client.onCreate = func() {
				client.putTopic("a/b/c", kafkatopic.TopicOut{TopicName: "c"})
			}

			require.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"}))
			assert.EqualValues(t, 1, client.createCalled)
		})
	})

	t.Run("topic is still missing after conflict", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, rep, client := setup(t)
			require.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"}))
			assert.EqualValues(t, 2, client.createCalled)
		})
	})

	// The name may be the old topic's: only a list started after the POST confirms it.
	// Another resource's Exists can start a relist just before the POST and leave it cached.
	t.Run("list started before the POST shows the name", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, rep, client := setup(t)
			rep.conflictRetryDelay = time.Second // the next attempt reuses the cached list
			client.onCreate = func() {
				if atomic.LoadInt32(&client.createCalled) > 0 {
					return
				}
				rep.Lock()
				defer rep.Unlock()
				serviceKey := newKey("a", "b")
				rep.listed[serviceKey] = listing{
					topics:   map[string]bool{"c": true},
					started:  rep.now().Add(-time.Second),
					returned: rep.now(),
				}
				delete(rep.deleted, newKey(serviceKey, "c"))
			}

			require.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"}))
			assert.EqualValues(t, 2, client.createCalled)
		})
	})
}

// TestRecreateRetriesAlreadyExists retries "already exists" after Delete, in any letter case.
func TestRecreateRetriesAlreadyExists(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &fakeTopicClient{createErr: []error{
			avngen.Error{Status: 409, Message: "already exists"},
			avngen.Error{Status: 409, Message: "Topic Already Exists"},
		}}
		rep := newRepository(client)
		ctx := t.Context()
		require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
		// A plan-time lookup can already see the name missing before Create.
		found, err := rep.Exists(ctx, "a", "b", "c")
		require.NoError(t, err)
		assert.False(t, found)
		require.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"}))
		assert.EqualValues(t, 3, client.createCalled)
	})
}

// The lifecycle reads the topic before Create, which can relist after listLag.
// Kafka can still hold the old topic, so a late recreate must retry "already exists" too.
func TestRecreateAfterListLag(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rep, client := newCachedTopicRepository(t, "c")
		require.NoError(t, rep.Delete(t.Context(), "a", "b", "c"))
		client.deleteTopic("a/b/c")
		forceRelist(t, rep, "a", "b")
		time.Sleep(rep.listLag)

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		found, err := rep.Exists(ctx, "a", "b", "c")
		require.NoError(t, err)
		assert.False(t, found)

		client.createErr = []error{avngen.Error{Status: 409, Message: "already exists"}}
		require.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"}))
		assert.EqualValues(t, 2, client.createCalled)
	})
}

func TestRecreateTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		exists := avngen.Error{Status: 409, Message: "already exists"}
		client := &fakeTopicClient{createErr: slices.Repeat([]error{exists}, 100)}
		rep := newRepository(client)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
		err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, exists.Message)
		assert.False(t, avngen.IsAlreadyExists(err), "a timed-out create must not adopt a topic still being deleted")
		assert.Empty(t, rep.created)
	})
}

func TestRecreateStopsOnOtherErrors(t *testing.T) {
	for _, createErr := range []avngen.Error{
		{Status: 400, Message: "invalid value"},
		{Status: 409, Message: "Topic 'c' is reserved for internal use"},
	} {
		t.Run(createErr.Message, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := &fakeTopicClient{createErr: []error{createErr}}
				rep := newRepository(client)
				ctx := t.Context()
				require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
				err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
				require.EqualError(t, err, "topic create error: "+createErr.Error())
				assert.EqualValues(t, 1, client.createCalled)
				assert.Empty(t, rep.created)
			})
		})
	}
}

func TestRecreateStopsOnListError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rep, client := newCachedTopicRepository(t, "c")
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
		client.v1ListErr = fmt.Errorf("list failed")
		err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
		require.EqualError(t, err, "topic create error: list failed")
		assert.Zero(t, client.createCalled)
		assert.Empty(t, rep.created)
	})
}

// A retry's "already exists" can't identify the topic while the old name is still listed.
func TestRecreateWaitsForName(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rep, client := newCachedTopicRepository(t, "c")
		ctx, cancel := context.WithTimeout(t.Context(), rep.listLag+rep.listMaxAge)
		defer cancel()
		require.NoError(t, rep.Delete(ctx, "a", "b", "c"))
		err := rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "c"})
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Zero(t, client.createCalled)
		assert.Empty(t, rep.created)
	})
}

func TestRecreateSharesList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		topics := []string{"orders", "invoices", "products"}
		rep, client := newCachedTopicRepository(t, topics...)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		for _, name := range topics {
			require.NoError(t, rep.Delete(ctx, "a", "b", name))
		}
		var wg sync.WaitGroup
		for _, name := range topics {
			wg.Go(func() {
				assert.NoError(t, rep.Create(ctx, "a", "b", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: name}))
			})
		}
		time.Sleep(rep.listMaxAge)
		synctest.Wait()
		assert.Zero(t, client.createCalled)
		for _, name := range topics {
			client.deleteTopic("a/b/" + name)
		}
		wg.Wait()
		assert.EqualValues(t, len(topics), client.createCalled)
		assert.EqualValues(t, 3, client.v1ListCalled, "initial list, still deleting, then gone")
		assert.Zero(t, client.v2ListCalled)
	})
}

func TestCreateRetries(t *testing.T) {
	cases := []struct {
		name         string
		createErr    []error
		expectErr    error
		expectCalled int32
	}{
		{
			name:         "bad request error",
			createErr:    []error{fmt.Errorf("invalid value")},
			expectErr:    fmt.Errorf("topic create error: invalid value"),
			expectCalled: 1, // exits on the first unknown error
		},
		{
			name: "emulates case when 501 retried in client and then 409 received (ignores 409)",
			createErr: []error{
				avngen.Error{Status: 409, Message: "already exists"},
			},
			expectCalled: 1, // exists on the first call as it means the topic is created
		},
		{
			name:         "already exists in another case",
			createErr:    []error{avngen.Error{Status: 409, Message: "Topic Already Exists"}},
			expectCalled: 1,
		},
		{
			name:         "conflict other than already exists",
			createErr:    []error{avngen.Error{Status: 409, Message: "reserved"}},
			expectErr:    fmt.Errorf("topic create error: [409 ]: reserved"),
			expectCalled: 1,
		},
	}

	for _, opt := range cases {
		t.Run(opt.name, func(t *testing.T) {
			client := &fakeTopicClient{
				createErr: opt.createErr,
			}

			ctx := context.Background()
			rep := newTestRepository(client)

			req := &kafkatopic.ServiceKafkaTopicCreateIn{
				TopicName: "my-topic",
			}
			err := rep.Create(ctx, "foo", "bar", req)
			// Check the error message using EqualError because the error is wrapped
			if opt.expectErr == nil {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, opt.expectErr.Error())
			}
			assert.Equal(t, opt.expectCalled, client.createCalled)

			// A failed create doesn't keep the name
			ok, err := rep.Exists(ctx, "foo", "bar", "my-topic")
			require.NoError(t, err)
			assert.Equal(t, opt.expectErr == nil, ok)
		})
	}
}
