package organizationpermission

import (
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/organization"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// A saved state would be tainted, and its replacement revokes all direct grants.
func TestCreateSavesNoStateWhenReadFails(t *testing.T) {
	const (
		orgID   = "org1234567890"
		kind    = organization.ResourceTypeProject
		project = "shop"
	)
	readErr := avngen.Error{Status: http.StatusInternalServerError}
	grants := []organization.PermissionOut{{
		PrincipalId:   "u1",
		PrincipalType: organization.PrincipalTypeUser,
		Permissions:   []string{"developer"},
	}}

	for _, tc := range []struct {
		name    string
		readErr error
	}{
		{name: "read succeeds"},
		{name: "read fails", readErr: readErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The mock fails on a second read after the write.
			client := avngen.NewMockClient(t)
			client.EXPECT().PermissionsGet(mock.Anything, orgID, kind, project).Return(nil, nil).Once()
			client.EXPECT().
				PermissionsSet(
					mock.Anything,
					orgID,
					kind,
					project,
					&organization.PermissionsSetIn{Permissions: []organization.PermissionIn{{
						PrincipalId:   "u1",
						PrincipalType: organization.PrincipalTypeUser,
						Permissions:   []string{"developer"},
					}}},
				).
				Return(nil).
				Once()
			client.EXPECT().PermissionsGet(mock.Anything, orgID, kind, project).Return(grants, tc.readErr).Once()

			d, err := Resource.NewData(protocore.WithPlan(map[string]any{
				"organization_id": orgID,
				"resource_type":   string(kind),
				"resource_id":     project,
				"permissions": []any{map[string]any{
					"principal_id":   "u1",
					"principal_type": "user",
					"permissions":    []any{"developer"},
				}},
			}))
			require.NoError(t, err)

			saved := false
			err = protocore.New(client, nil).Create(t.Context(), Resource, d, func() { saved = true })
			require.ErrorIs(t, err, tc.readErr)
			require.False(t, saved)
		})
	}
}
