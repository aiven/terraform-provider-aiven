package clickhouse

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/clickhouse"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type Grantee struct {
	User string
	Role string
}

type PrivilegeGrant struct {
	Grantee   Grantee
	Database  string
	Table     string
	Column    string
	Privilege string
	WithGrant bool
}

type RoleGrant struct {
	Grantee Grantee
	Role    string
}

func userOrRole(g Grantee) string {
	if g.User != "" {
		return g.User
	}
	return g.Role
}

func CreateRoleGrant(
	ctx context.Context,
	client *aiven.Client,
	projectName string,
	serviceName string,
	grant RoleGrant,
) error {
	query := createRoleGrantStatement(grant)

	log.Println("[DEBUG] Clickhouse: create role grant query: ", query)
	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	return err
}

func RevokeRoleGrant(
	ctx context.Context,
	client *aiven.Client,
	projectName string,
	serviceName string,
	grant RoleGrant,
) error {
	query := revokeRoleGrantStatement(grant)

	log.Println("[DEBUG] privilege revocation query: ", query)
	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	return err
}

func CreatePrivilegeGrant(
	ctx context.Context,
	client *aiven.Client,
	projectName string,
	serviceName string,
	grant PrivilegeGrant,
) error {
	query := createPrivilegeGrantStatement(grant)

	log.Println("[DEBUG] Clickhouse: create privilege grant query: ", query)
	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	return err
}

// ReadGrants returns the privileges and the roles granted to the grantee.
func ReadGrants(
	ctx context.Context,
	client avngen.Client,
	projectName string,
	serviceName string,
	grantee Grantee,
) ([]PrivilegeGrant, []RoleGrant, error) {
	privileges, roles, err := listGrants(ctx, client, projectName, serviceName, grantee)
	if grantee.User != "" && protocore.IsForbidden(err) {
		// The user list rejects a token with only service:data:write and service:secrets:read,
		// SQL accepts it. The fallback keeps such tokens working, without a warning:
		// read_only is the recommended permission for reads, but not a requirement
		listErr := err
		privileges, roles, err = queryUserGrants(ctx, client, projectName, serviceName, grantee.User)
		// IsNotFound sees only the first API error: a 404 stays alone,
		// so the read removes the grant of a deleted service
		if err != nil && !avngen.IsNotFound(err) {
			err = errors.Join(listErr, err)
		}
	}
	if err != nil {
		return nil, nil, err
	}

	privilegeGrants := make([]PrivilegeGrant, 0, len(privileges))
	for _, p := range privileges {
		// skip partial revokes as we dont track them in the schema yet
		if p.IsPartialRevoke {
			continue
		}

		// Named collections have an empty database and aren't supported
		// @see https://github.com/ClickHouse/ClickHouse/issues/80853
		if p.Database != nil && *p.Database == "" {
			tflog.Debug(ctx, "Skipping named collection privilege grant", map[string]any{
				"grantee":   grantee,
				"privilege": p.AccessType,
			})
			continue
		}

		privilegeGrants = append(privilegeGrants, PrivilegeGrant{
			Grantee:   grantee,
			Database:  lo.FromPtrOr(p.Database, "*"),
			Table:     lo.FromPtr(p.Table),
			Column:    lo.FromPtr(p.Column),
			Privilege: p.AccessType,
			WithGrant: p.GrantOption,
		})
	}

	roleGrants := make([]RoleGrant, 0, len(roles))
	for _, r := range roles {
		roleGrants = append(roleGrants, RoleGrant{Grantee: grantee, Role: r.Name})
	}
	return privilegeGrants, roleGrants, nil
}

// listGrants reads the grants with the list endpoints, which the read_only role can call
func listGrants(
	ctx context.Context,
	client avngen.Client,
	projectName string,
	serviceName string,
	grantee Grantee,
) ([]clickhouse.PrivilegeOut, []clickhouse.RoleOut, error) {
	if grantee.User != "" {
		users, err := client.ServiceClickHouseUserList(ctx, projectName, serviceName)
		if err != nil {
			return nil, nil, err
		}
		for _, u := range users {
			if u.Name == grantee.User {
				return u.Privileges, u.Roles, nil
			}
		}
		return nil, nil, nil
	}

	roles, err := client.ServiceClickHouseRoleList(ctx, projectName, serviceName)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range roles {
		if r.Name == grantee.Role {
			return r.Privileges, r.Roles, nil
		}
	}
	return nil, nil, nil
}

// queryUserGrants reads these columns by position
const (
	userPrivilegesQuery = "SELECT user_name, access_type, database, table, column, " +
		"toBool(is_partial_revoke), toBool(grant_option) FROM system.grants"
	userRolesQuery = "SELECT user_name, granted_role_name FROM system.role_grants"
)

// queryUserGrants reads the user's grants from the system tables with SQL, for
// tokens that can query but can't list users
func queryUserGrants(
	ctx context.Context,
	client avngen.Client,
	projectName string,
	serviceName string,
	userName string,
) ([]clickhouse.PrivilegeOut, []clickhouse.RoleOut, error) {
	var privileges []clickhouse.PrivilegeOut
	var roles []clickhouse.RoleOut
	for q, columns := range map[string]int{userPrivilegesQuery: 7, userRolesQuery: 2} {
		in := &clickhouse.ServiceClickHouseQueryIn{Database: defaultDatabase, Query: q}
		out, err := client.ServiceClickHouseQuery(ctx, projectName, serviceName, in)
		if err != nil {
			return nil, nil, err
		}
		for _, row := range out.Data {
			// The string columns come first and are nullable, except the second one
			valid := len(row) == columns
			strs := make([]*string, min(len(row), 5))
			for i := range strs {
				switch v := row[i].(type) {
				case nil:
				case string:
					strs[i] = &v
				default:
					valid = false
				}
			}
			var isPartialRevoke, grantOption bool
			if valid && q == userPrivilegesQuery {
				var ok1, ok2 bool
				isPartialRevoke, ok1 = row[5].(bool)
				grantOption, ok2 = row[6].(bool)
				valid = ok1 && ok2
			}
			if !valid || strs[1] == nil {
				return nil, nil, fmt.Errorf("unexpected row %v for query %q", row, q)
			}

			if lo.FromPtr(strs[0]) != userName {
				continue
			}
			if q == userRolesQuery {
				roles = append(roles, clickhouse.RoleOut{Name: *strs[1]})
				continue
			}
			privileges = append(privileges, clickhouse.PrivilegeOut{
				AccessType:      *strs[1],
				Database:        strs[2],
				Table:           strs[3],
				Column:          strs[4],
				IsPartialRevoke: isPartialRevoke,
				GrantOption:     grantOption,
			})
		}
	}
	return privileges, roles, nil
}

func RevokePrivilegeGrant(
	ctx context.Context,
	client *aiven.Client,
	projectName string,
	serviceName string,
	grant PrivilegeGrant,
) error {
	query := revokePrivilegeGrantStatement(grant)

	log.Println("[DEBUG] privilege revocation query: ", query)
	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	return err
}

func createRoleGrantStatement(grant RoleGrant) string {
	return fmt.Sprintf("GRANT %s TO %s", escape(grant.Role), escape(userOrRole(grant.Grantee)))
}

func revokeRoleGrantStatement(grant RoleGrant) string {
	return fmt.Sprintf("REVOKE %s FROM %s", escape(grant.Role), escape(userOrRole(grant.Grantee)))
}

func createPrivilegeGrantStatement(grant PrivilegeGrant) string {
	b := new(strings.Builder)

	b.WriteString("GRANT")
	b.WriteString(" ")
	b.WriteString(grant.Privilege)

	if len(grant.Column) > 0 {
		b.WriteString(fmt.Sprintf("(%s)", escape(grant.Column)))
	}

	// do not escape the asterisk as it is a wildcard
	if grant.Database == "*" {
		b.WriteString(" ON *")
	} else {
		b.WriteString(fmt.Sprintf(" ON %s", escape(grant.Database)))
	}

	if len(grant.Table) > 0 {
		b.WriteString(fmt.Sprintf(".%s", escape(grant.Table)))
	} else {
		b.WriteString(".*")
	}

	b.WriteString(fmt.Sprintf(" TO %s", escape(userOrRole(grant.Grantee))))

	if grant.WithGrant {
		b.WriteString(" WITH GRANT OPTION")
	}

	return b.String()
}

func revokePrivilegeGrantStatement(grant PrivilegeGrant) string {
	b := new(strings.Builder)

	b.WriteString("REVOKE")
	b.WriteString(" ")
	b.WriteString(grant.Privilege)

	if len(grant.Column) > 0 {
		b.WriteString(fmt.Sprintf("(%s)", escape(grant.Column)))
	}

	// do not escape the asterisk as it is a wildcard
	if grant.Database == "*" {
		b.WriteString(" ON *")
	} else {
		b.WriteString(fmt.Sprintf(" ON %s", escape(grant.Database)))
	}

	if len(grant.Table) > 0 {
		b.WriteString(fmt.Sprintf(".%s", escape(grant.Table)))
	} else {
		b.WriteString(".*")
	}

	b.WriteString(fmt.Sprintf(" FROM %s", escape(userOrRole(grant.Grantee))))
	return b.String()
}
