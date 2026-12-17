package kafkatopicrepository

import (
	"context"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateRetriesNotAvailable(t *testing.T) {
	notAvailable := avngen.Error{Status: http.StatusConflict, Message: "Topic is not yet available"}
	client := &fakeTopicClient{updateErrs: []error{notAvailable, notAvailable}}
	rep := newRepository(client)
	rep.updateRetryDelay = 0

	err := rep.Update(context.Background(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
	require.NoError(t, err)
	assert.EqualValues(t, 3, client.updateCalled)
}

func topicConflict(code, message string) avngen.Error {
	return avngen.Error{Status: http.StatusConflict, Message: message, Errors: []any{
		map[string]any{"error_code": code, "message": message},
	}}
}

func TestUpdateConflictCodes(t *testing.T) {
	for _, tc := range []struct {
		code  string
		retry bool
	}{
		{"kafka_topic_not_synchronized", true},
		{"kafka_partition_reassignment_in_progress", true},
		{"kafka_topic_queued_for_deletion", false},
		{"kafka_topic_reserved", false},
		{"unknown", false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			conflict := topicConflict(tc.code, "conflict")
			client := &fakeTopicClient{updateErrs: []error{conflict}}
			rep := newRepository(client)
			rep.updateRetryDelay = 0
			err := rep.Update(t.Context(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
			if tc.retry {
				require.NoError(t, err)
				require.EqualValues(t, 2, client.updateCalled)
			} else {
				require.ErrorContains(t, err, conflict.Message)
				require.EqualValues(t, 1, client.updateCalled)
			}
		})
	}
}

func TestUpdateConflictWithoutCode(t *testing.T) {
	conflict := avngen.Error{Status: http.StatusConflict, Message: "partition reassignment is in progress"}
	require.True(t, retryTopicUpdate(conflict))
	require.False(t, retryTopicUpdate(topicConflict("kafka_topic_reserved", conflict.Message)))
	require.False(t, retryTopicUpdate(avngen.Error{Status: http.StatusConflict, Message: "other conflict"}))
}

func TestUpdateTimeoutKeepsConflict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conflict := topicConflict("kafka_partition_reassignment_in_progress", "partition reassignment is in progress")
		client := &fakeTopicClient{updateErrs: []error{conflict, conflict}}
		rep := newRepository(client)
		rep.updateRetryDelay = time.Second
		ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer cancel()
		err := rep.Update(ctx, "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorContains(t, err, conflict.Message)
		require.EqualValues(t, 2, client.updateCalled)
	})
}

func TestUpdateFailsOtherErrors(t *testing.T) {
	client := &fakeTopicClient{updateErrs: []error{avngen.Error{Status: http.StatusBadRequest, Message: "bad"}}}
	rep := newRepository(client)
	rep.updateRetryDelay = 0

	err := rep.Update(context.Background(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
	require.ErrorContains(t, err, "bad")
	assert.EqualValues(t, 1, client.updateCalled)
}
