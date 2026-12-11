package flinkjarapplicationdeployment

import (
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestDeleteView(t *testing.T) {
	newData := func(t *testing.T) protocore.ResourceData {
		d, err := protocore.NewData(resourceSchemaInternal(), Resource.IdentityFields, protocore.WithState(map[string]any{
			"id":             "p/s/app/dep",
			"project":        "p",
			"service_name":   "s",
			"application_id": "app",
			"deployment_id":  "dep",
		}))
		require.NoError(t, err)
		return d
	}

	t.Run("a canceled deployment is deleted on the next attempt", func(t *testing.T) {
		ctx := t.Context()
		client := avngen.NewMockClient(t)
		client.EXPECT().ServiceFlinkCancelJarApplicationDeployment(ctx, "p", "s", "app", "dep").Return(nil, nil).Once()

		err := deleteView(ctx, client, newData(t))
		require.ErrorIs(t, err, errCanceled)
		require.NotErrorIs(t, err, protocore.ErrDeleteStateFailed, "DeleteState must retry it")
	})

	t.Run("nothing to cancel deletes", func(t *testing.T) {
		ctx := t.Context()
		deleteErr := avngen.Error{Status: http.StatusConflict, Message: "still canceling"}
		client := avngen.NewMockClient(t)
		client.EXPECT().
			ServiceFlinkCancelJarApplicationDeployment(ctx, "p", "s", "app", "dep").
			Return(nil, avngen.Error{Status: http.StatusBadRequest}).
			Once()
		client.EXPECT().ServiceFlinkDeleteJarApplicationDeployment(ctx, "p", "s", "app", "dep").Return(nil, deleteErr).Once()

		require.ErrorIs(t, deleteView(ctx, client, newData(t)), deleteErr)
	})
}
