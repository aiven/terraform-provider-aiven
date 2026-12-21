package clickhouse

import (
	"context"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/clickhouse"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestReadGrants(t *testing.T) {
	privileges := []clickhouse.PrivilegeOut{
		{
			AccessType:  "SELECT",
			Database:    lo.ToPtr("db"),
			Table:       lo.ToPtr("t"),
			Column:      lo.ToPtr("c"),
			GrantOption: true,
		},
		{AccessType: "SYSTEM RELOAD"},
		{
			AccessType:      "INSERT",
			Database:        lo.ToPtr("db"),
			IsPartialRevoke: true,
		},
		{
			AccessType: "NAMED COLLECTION",
			Database:   lo.ToPtr(""),
		},
	}
	roles := []clickhouse.RoleOut{{Name: "reader"}}

	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceClickHouseUserList(context.Background(), "project", "service").
		Return([]clickhouse.UserOut{
			{Name: "other", Roles: []clickhouse.RoleOut{{Name: "writer"}}},
			{Name: "alice", Privileges: privileges, Roles: roles},
		}, nil)
	client.EXPECT().
		ServiceClickHouseRoleList(context.Background(), "project", "service").
		Return([]clickhouse.ServiceClickHouseRoleListOut{
			{Name: "analyst", Privileges: privileges, Roles: roles},
		}, nil)

	for _, grantee := range []Grantee{{User: "alice"}, {Role: "analyst"}} {
		privilegeGrants, roleGrants, err := ReadGrants(context.Background(), client, "project", "service", grantee)
		require.NoError(t, err)

		expectedPrivileges := []PrivilegeGrant{
			{
				Grantee:   grantee,
				Database:  "db",
				Table:     "t",
				Column:    "c",
				Privilege: "SELECT",
				WithGrant: true,
			},
			{
				Grantee:   grantee,
				Database:  "*",
				Privilege: "SYSTEM RELOAD",
			},
		}
		assert.Equal(t, expectedPrivileges, privilegeGrants)
		assert.Equal(t, []RoleGrant{{Grantee: grantee, Role: "reader"}}, roleGrants)
	}
}

func TestReadGrantsUnknownGrantee(t *testing.T) {
	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceClickHouseRoleList(context.Background(), "project", "service").
		Return([]clickhouse.ServiceClickHouseRoleListOut{{Name: "analyst"}}, nil)

	privilegeGrants, roleGrants, err := ReadGrants(
		context.Background(),
		client,
		"project",
		"service",
		Grantee{Role: "missing"},
	)
	require.NoError(t, err)
	assert.Empty(t, privilegeGrants)
	assert.Empty(t, roleGrants)
}

func TestReadGrantsError(t *testing.T) {
	apiErr := avngen.Error{Status: http.StatusInternalServerError, Message: "boom"}
	forbidden := avngen.Error{Status: http.StatusForbidden}
	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceClickHouseUserList(context.Background(), "project", "service").
		Return(nil, apiErr)
	client.EXPECT().
		ServiceClickHouseRoleList(context.Background(), "project", "service").
		Return(nil, forbidden)

	tests := []struct {
		grantee Grantee
		wantErr error
	}{
		{grantee: Grantee{User: "alice"}, wantErr: apiErr},
		// Only the user list falls back to SQL
		{grantee: Grantee{Role: "analyst"}, wantErr: forbidden},
	}
	for _, tt := range tests {
		privilegeGrants, roleGrants, err := ReadGrants(
			context.Background(),
			client,
			"project",
			"service",
			tt.grantee,
		)
		require.ErrorIs(t, err, tt.wantErr)
		assert.Nil(t, privilegeGrants)
		assert.Nil(t, roleGrants)
	}
}

func expectUserQuery(client *avngen.MockClient, project, service, query string, data [][]any) {
	client.EXPECT().
		ServiceClickHouseQuery(
			mock.Anything,
			project,
			service,
			&clickhouse.ServiceClickHouseQueryIn{Database: defaultDatabase, Query: query},
		).
		Return(&clickhouse.ServiceClickHouseQueryOut{Data: data}, nil)
}

func TestReadGrantsSQLFallback(t *testing.T) {
	forbidden := avngen.Error{Status: http.StatusForbidden}

	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceClickHouseUserList(mock.Anything, "project", "service").
		Return(nil, forbidden)
	expectUserQuery(client, "project", "service", userPrivilegesQuery, [][]any{
		{"alice", "SELECT", "db", "t", "c", false, true},
		{"alice", "SYSTEM RELOAD", nil, nil, nil, false, false},
		{"alice", "INSERT", "db", nil, nil, true, false},
		{"bob", "DELETE", "db", nil, nil, false, false},
		{nil, "SHOW", "db", nil, nil, false, false},
	})
	expectUserQuery(client, "project", "service", userRolesQuery, [][]any{
		{"alice", "reader"},
		{"bob", "writer"},
		{nil, "admin"},
	})

	grantee := Grantee{User: "alice"}
	privilegeGrants, roleGrants, err := ReadGrants(context.Background(), client, "project", "service", grantee)
	require.NoError(t, err)
	expectedPrivileges := []PrivilegeGrant{
		{
			Grantee:   grantee,
			Database:  "db",
			Table:     "t",
			Column:    "c",
			Privilege: "SELECT",
			WithGrant: true,
		},
		{
			Grantee:   grantee,
			Database:  "*",
			Privilege: "SYSTEM RELOAD",
		},
	}
	assert.Equal(t, expectedPrivileges, privilegeGrants)
	assert.Equal(t, []RoleGrant{{Grantee: grantee, Role: "reader"}}, roleGrants)

	unexpectedRows := map[string]struct {
		query string
		row   []any
	}{
		"short privilege":   {query: userPrivilegesQuery, row: []any{"alice", "SELECT"}},
		"empty role":        {query: userRolesQuery, row: []any{}},
		"numeric database":  {query: userPrivilegesQuery, row: []any{"alice", "SELECT", 1, nil, nil, false, false}},
		"null access type":  {query: userPrivilegesQuery, row: []any{"alice", nil, "db", nil, nil, false, false}},
		"numeric flag":      {query: userPrivilegesQuery, row: []any{"alice", "SELECT", "db", nil, nil, 0, false}},
		"null role name":    {query: userRolesQuery, row: []any{"alice", nil}},
		"numeric user name": {query: userRolesQuery, row: []any{1, "reader"}},
	}
	for name, tt := range unexpectedRows {
		t.Run(name, func(t *testing.T) {
			client := avngen.NewMockClient(t)
			client.EXPECT().
				ServiceClickHouseUserList(mock.Anything, "project", "service").
				Return(nil, forbidden)
			expectUserQuery(client, "project", "service", tt.query, [][]any{tt.row})
			client.EXPECT().
				ServiceClickHouseQuery(mock.Anything, "project", "service", mock.Anything).
				Return(&clickhouse.ServiceClickHouseQueryOut{}, nil).
				Maybe()

			_, _, err := ReadGrants(context.Background(), client, "project", "service", grantee)
			require.ErrorContains(t, err, "unexpected row")
		})
	}

	t.Run("both forbidden", func(t *testing.T) {
		queryErr := avngen.Error{Status: http.StatusForbidden, Message: "query"}
		client := avngen.NewMockClient(t)
		client.EXPECT().
			ServiceClickHouseUserList(mock.Anything, "project", "service").
			Return(nil, forbidden)
		client.EXPECT().
			ServiceClickHouseQuery(mock.Anything, "project", "service", mock.Anything).
			Return(nil, queryErr)

		_, _, err := ReadGrants(context.Background(), client, "project", "service", grantee)
		require.ErrorIs(t, err, forbidden)
		require.ErrorIs(t, err, queryErr)
	})
}

func TestResourceClickhouseGrantRead(t *testing.T) {
	privileges := []clickhouse.PrivilegeOut{{AccessType: "SELECT", Database: lo.ToPtr("db")}}
	roles := []clickhouse.RoleOut{{Name: "reader"}}

	client := avngen.NewMockClient(t)
	client.EXPECT().
		ServiceClickHouseUserList(mock.Anything, "project", "service").
		Return(
			[]clickhouse.UserOut{{Name: "alice", Privileges: privileges, Roles: roles}},
			nil,
		)
	client.EXPECT().
		ServiceClickHouseRoleList(mock.Anything, "project", "service").
		Return(
			[]clickhouse.ServiceClickHouseRoleListOut{{Name: "analyst", Privileges: privileges, Roles: roles}},
			nil,
		)
	client.EXPECT().
		ServiceClickHouseRoleList(mock.Anything, "project", "gone").
		Return(nil, avngen.Error{Status: http.StatusNotFound})
	client.EXPECT().
		ServiceClickHouseUserList(mock.Anything, "project", "fallback").
		Return(nil, avngen.Error{Status: http.StatusForbidden})
	expectUserQuery(client, "project", "fallback", userPrivilegesQuery, [][]any{
		{"alice", "SELECT", "db", nil, nil, false, false},
	})
	expectUserQuery(client, "project", "fallback", userRolesQuery, [][]any{{"alice", "reader"}})
	client.EXPECT().
		ServiceClickHouseUserList(mock.Anything, "project", "deleted").
		Return(nil, avngen.Error{Status: http.StatusForbidden})
	client.EXPECT().
		ServiceClickHouseQuery(mock.Anything, "project", "deleted", mock.Anything).
		Return(nil, avngen.Error{Status: http.StatusNotFound})

	tests := []struct {
		id       string
		wantUser string
		wantRole string
	}{
		{id: "project/service/user/alice", wantUser: "alice"},
		{id: "project/service/role/analyst", wantRole: "analyst"},
		{id: "project/fallback/user/alice", wantUser: "alice"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, ResourceClickhouseGrant().Schema, nil)
			d.SetId(tt.id)
			err := resourceClickhouseGrantRead(context.Background(), d, client)
			require.NoError(t, err)
			assert.Equal(t, tt.id, d.Id())
			assert.Equal(t, tt.wantUser, d.Get("user"))
			assert.Equal(t, tt.wantRole, d.Get("role"))

			expectedPrivilege := map[string]any{
				"privilege":  "SELECT",
				"database":   "db",
				"table":      "",
				"column":     "",
				"with_grant": false,
			}
			expectedRole := map[string]any{"role": "reader"}
			assert.Equal(t, []any{expectedPrivilege}, d.Get("privilege_grant").(*schema.Set).List())
			assert.Equal(t, []any{expectedRole}, d.Get("role_grant").(*schema.Set).List())
		})
	}

	// The second one fails the list with 403, then the SQL fallback with 404
	for _, id := range []string{"project/gone/role/analyst", "project/deleted/user/alice"} {
		t.Run("service not found "+id, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, ResourceClickhouseGrant().Schema, nil)
			d.SetId(id)
			err := resourceClickhouseGrantRead(context.Background(), d, client)
			require.NoError(t, err)
			assert.Empty(t, d.Id())
		})
	}

	t.Run("invalid ID", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, ResourceClickhouseGrant().Schema, nil)
		d.SetId("bad")
		err := resourceClickhouseGrantRead(context.Background(), d, client)
		require.ErrorContains(t, err, "invalid resource id")
	})
}
