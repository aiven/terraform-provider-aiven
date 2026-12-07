package kafkatopicrepository

import (
	"context"
	"net/http"
	"testing"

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

func TestUpdateFailsOtherErrors(t *testing.T) {
	client := &fakeTopicClient{updateErrs: []error{avngen.Error{Status: http.StatusBadRequest, Message: "bad"}}}
	rep := newRepository(client)
	rep.updateRetryDelay = 0

	err := rep.Update(context.Background(), "a", "b", "c", new(kafkatopic.ServiceKafkaTopicUpdateIn))
	require.ErrorContains(t, err, "bad")
	assert.EqualValues(t, 1, client.updateCalled)
}
