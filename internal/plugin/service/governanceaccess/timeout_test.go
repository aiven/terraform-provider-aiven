package governanceaccess

import (
	"errors"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestGovernanceAccessTimeoutUpdate(t *testing.T) {
	t.Parallel()

	const org, access = "org1234567890", "access-1"
	values := func(timeout string) map[string]any {
		return map[string]any{
			"id": org + "/" + access, "organization_id": org, "access_id": access,
			"timeouts": map[string]any{"update": timeout},
		}
	}
	client := avngen.NewMockClient(t)
	client.EXPECT().OrganizationGovernanceAccessGet(mock.Anything, org, access).
		Return(nil, errors.New("read unavailable")).Maybe()

	d, err := Resource.NewData(protocore.WithState(values("20m")), protocore.WithPlan(values("21m")))
	require.NoError(t, err)
	hub := protocore.New(client, nil)
	changed, err := hub.Update(t.Context(), Resource, d, nil)
	require.NoError(t, err)
	require.False(t, changed)
	client.AssertNumberOfCalls(t, "OrganizationGovernanceAccessGet", 0)
}
