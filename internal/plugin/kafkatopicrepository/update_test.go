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
	rep.conflictRetryDelay = 0

	err := rep.Update(context.Background(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
	require.NoError(t, err)
	assert.EqualValues(t, 3, client.updateCalled)
}

func TestUpdateTimeoutKeepsConflict(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		conflict := avngen.Error{Status: http.StatusConflict, Message: "partition reassignment is in progress"}
		client := &fakeTopicClient{updateErrs: []error{conflict, conflict}}
		rep := newRepository(client)
		rep.conflictRetryDelay = time.Second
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
	rep.conflictRetryDelay = 0

	err := rep.Update(context.Background(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
	require.ErrorContains(t, err, "bad")
	assert.EqualValues(t, 1, client.updateCalled)
}
