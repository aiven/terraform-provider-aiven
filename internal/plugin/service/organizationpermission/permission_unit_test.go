package organizationpermission

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/organization"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestPermissionLifecycle(t *testing.T) {
	t.Parallel()

	const (
		org     = "org1234567890"
		kind    = organization.ResourceTypeProject
		project = "fixture"
		id      = org + "/project/" + project
	)
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	hub := protocore.New(client, nil)
	r := *Resource
	r.RefreshState = &protocore.RefreshStateOptions{RetryDelay: time.Millisecond}

	plan := func(users ...string) map[string]any {
		permissions := make([]any, len(users))
		for i, user := range users {
			permissions[i] = map[string]any{
				"principal_id":   user,
				"principal_type": "user",
				"permissions":    []any{"developer"},
			}
		}
		return map[string]any{
			"organization_id": org,
			"resource_type":   string(kind),
			"resource_id":     project,
			"permissions":     permissions,
		}
	}
	expectWrite := func(users ...string) {
		in := make([]organization.PermissionIn, len(users))
		out := make([]organization.PermissionOut, len(users))
		for i, user := range users {
			in[i] = organization.PermissionIn{
				PrincipalId: user, PrincipalType: organization.PrincipalTypeUser, Permissions: []string{"developer"},
			}
			out[i] = organization.PermissionOut{
				PrincipalId: user, PrincipalType: organization.PrincipalTypeUser, Permissions: []string{"developer"},
				CreateTime: time.Unix(1, 0).UTC(), UpdateTime: time.Unix(2, 0).UTC(),
			}
		}
		api.PermissionsSet(mock.Anything, org, kind, project, &organization.PermissionsSetIn{Permissions: in}).Return(nil).Once()
		if len(users) != 0 {
			slices.Reverse(out)
			api.PermissionsGet(mock.Anything, org, kind, project).Return(out, nil).Once()
		}
	}

	// Only the conflict check and the hub's post-write refresh should read the permissions.
	api.PermissionsGet(mock.Anything, org, kind, project).Return(nil, nil).Once()
	expectWrite("first", "second")
	created, err := r.NewData(protocore.WithPlan(plan("first", "second")))
	require.NoError(t, err)
	require.NoError(t, hub.Create(t.Context(), &r, created, nil))
	require.Equal(t, id, created.ID())
	require.Len(t, created.Get("permissions"), 2)
	require.Equal(t, "1970-01-01T00:00:01Z", protocore.FirstObject(created.Get("permissions"))["create_time"])

	// Exercise defensive retries on authorization errors and unexpected responses.
	api.PermissionsGet(mock.Anything, org, kind, project).Return(nil, avngen.Error{Status: http.StatusForbidden}).Once()
	api.PermissionsGet(mock.Anything, org, kind, project).Return(nil, nil).Once()
	api.PermissionsGet(mock.Anything, org, kind, project).Return([]organization.PermissionOut{{
		PrincipalId: "first", PrincipalType: organization.PrincipalTypeUser, Permissions: []string{"developer"},
	}}, nil).Once()
	api.PermissionsGet(mock.Anything, org, kind, project).Return([]organization.PermissionOut{{
		PrincipalId: "second", PrincipalType: organization.PrincipalTypeUser, Permissions: []string{"admin"},
	}}, nil).Once()
	expectWrite("second")
	updated, err := r.NewData(protocore.WithState(created.Result()), protocore.WithPlan(plan("second")))
	require.NoError(t, err)
	changed, err := hub.Update(t.Context(), &r, updated, nil)
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, id, updated.ID())
	require.Len(t, updated.Get("permissions"), 1)
	require.Equal(t, "second", protocore.FirstObject(updated.Get("permissions"))["principal_id"])
	require.Equal(t, "1970-01-01T00:00:02Z", protocore.FirstObject(updated.Get("permissions"))["update_time"])

	// An ordinary refresh must still report a grant that was removed outside Terraform.
	api.PermissionsGet(mock.Anything, org, kind, project).Return([]organization.PermissionOut{}, nil).Once()
	refreshed, err := r.NewData(protocore.WithState(updated.Result()))
	require.NoError(t, err)
	gone, err := hub.Read(t.Context(), &r, refreshed)
	require.NoError(t, err)
	require.False(t, gone)
	require.Empty(t, refreshed.Get("permissions"))

	expectWrite()
	deleting, err := r.NewData(protocore.WithState(updated.Result()))
	require.NoError(t, err)
	require.NoError(t, hub.Delete(t.Context(), &r, deleting))
}

func TestPermissionCreateBeforeRefresh(t *testing.T) {
	t.Setenv(envPermissionValidateConflict, "true")
	const (
		org     = "org1234567890"
		kind    = organization.ResourceTypeProject
		project = "fixture"
	)
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	hub := protocore.New(client, nil)
	plan := func() *protocore.Data {
		d, err := Resource.NewData(protocore.WithPlan(map[string]any{
			"organization_id": org,
			"resource_type":   string(kind),
			"resource_id":     project,
			"permissions": []any{map[string]any{
				"principal_id": "first", "principal_type": "user", "permissions": []any{"developer"},
			}},
		}))
		require.NoError(t, err)
		return d
	}
	grants := []organization.PermissionOut{{
		PrincipalId: "first", PrincipalType: organization.PrincipalTypeUser, Permissions: []string{"developer"},
		CreateTime: time.Unix(1, 0).UTC(), UpdateTime: time.Unix(2, 0).UTC(),
	}}
	// Both creates read while the first PUT is still pending.
	api.PermissionsGet(mock.Anything, org, kind, project).Return(nil, nil).Twice()
	api.PermissionsGet(mock.Anything, org, kind, project).Return(grants, nil).Once()
	first, second := plan(), plan()
	var duplicate error
	api.PermissionsSet(mock.Anything, org, kind, project, mock.Anything).Run(
		func(context.Context, string, organization.ResourceType, string, *organization.PermissionsSetIn) {
			duplicate = hub.Create(t.Context(), Resource, second, nil)
		}).Return(nil).Once()
	err := hub.Create(t.Context(), Resource, first, nil)
	require.NoError(t, err)
	require.ErrorIs(t, duplicate, protocore.ErrConflict)
	client.AssertNumberOfCalls(t, "PermissionsSet", 1)

	// Delete releases the claim. A remote conflict is still configurable and must
	// not reserve the identity when the preflight check fails.
	deleting, err := Resource.NewData(protocore.WithState(first.Result()))
	require.NoError(t, err)
	api.PermissionsSet(mock.Anything, org, kind, project, &organization.PermissionsSetIn{
		Permissions: []organization.PermissionIn{},
	}).Return(nil).Once()
	require.NoError(t, hub.Delete(t.Context(), Resource, deleting))
	api.PermissionsGet(mock.Anything, org, kind, project).Return(grants, nil).Times(3)
	require.ErrorContains(t, hub.Create(t.Context(), Resource, plan(), nil), "already has permissions configured")
	t.Setenv(envPermissionValidateConflict, "false")
	api.PermissionsSet(mock.Anything, org, kind, project, mock.Anything).Return(nil).Once()
	require.NoError(t, hub.Create(t.Context(), Resource, plan(), nil))
}

// A failed GET after a successful PUT must not schedule a replacement that
// removes all grants on the next apply.
func TestPermissionUnconfirmedCreate(t *testing.T) {
	t.Parallel()
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	const org = "org1234567890"
	const kind = organization.ResourceTypeProject
	api.PermissionsGet(mock.Anything, org, kind, "fixture").Return(nil, nil).Once()
	api.PermissionsSet(mock.Anything, org, kind, "fixture", mock.Anything).Return(nil).Once()
	readErr := avngen.Error{Status: http.StatusServiceUnavailable}
	api.PermissionsGet(mock.Anything, org, kind, "fixture").Return(nil, readErr).Once()
	d, err := Resource.NewData(protocore.WithPlan(map[string]any{
		"organization_id": org, "resource_type": string(kind), "resource_id": "fixture",
		"permissions": []any{map[string]any{
			"principal_id": "first", "principal_type": "user", "permissions": []any{"developer"},
		}},
	}))
	require.NoError(t, err)
	var saved bool
	err = protocore.New(client, nil).Create(t.Context(), Resource, d, func() { saved = true })
	require.ErrorIs(t, err, readErr)
	require.False(t, saved, "a tainted resource would revoke every direct grant on replacement")
}

func TestPermissionDuplicatePrincipal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		kind      string
		id        any
		duplicate bool
	}{
		{"duplicate", "user", "first", true},
		{"distinct user", "user", "second", false},
		{"different principal type", "user_group", "first", false},
		{"deferred", "user", protocore.Unknown, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := map[string]any{
				"organization_id": "org1234567890", "resource_type": "project", "resource_id": "fixture",
				"permissions": []any{
					map[string]any{"principal_id": "first", "principal_type": "user", "permissions": []any{"developer"}},
					map[string]any{"principal_id": tc.id, "principal_type": tc.kind, "permissions": []any{"admin"}},
				},
			}
			d, err := Resource.NewData(protocore.WithPlan(plan), protocore.WithPreservePlanValues())
			require.NoError(t, err)
			client := avngen.NewMockClient(t)
			err = protocore.New(client, nil).ModifyPlan(t.Context(), Resource, d)
			if tc.duplicate {
				require.ErrorContains(t, err, "one permissions block")
				require.ErrorContains(t, updatePermission(t.Context(), client, d), "one permissions block")
			} else {
				require.NoError(t, err)
			}
		})
	}
}
