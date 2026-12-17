package clickhouse

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/clickhouse"
)

func isUnknownRole(err error) bool {
	var e aiven.Error
	return errors.As(err, &e) && strings.Contains(e.Message, "Code: 511")
}

func CreateRole(ctx context.Context, client *aiven.Client, projectName, serviceName, roleName string) error {
	query := createRoleStatement(roleName)

	log.Println("[DEBUG] Clickhouse: create role query: ", query)

	// TODO inspect result?
	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	return err
}

func RoleExists(ctx context.Context, client avngen.Client, projectName, serviceName, roleName string) (bool, error) {
	roles, err := client.ServiceClickHouseRoleList(ctx, projectName, serviceName)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(roles, func(r clickhouse.ServiceClickHouseRoleListOut) bool {
		return r.Name == roleName
	}), nil
}

func DropRole(ctx context.Context, client *aiven.Client, projectName, serviceName, roleName string) error {
	query := dropRoleStatement(roleName)

	log.Println("[DEBUG] Clickhouse: drop role query: ", query)

	_, err := client.ClickHouseQuery.Query(ctx, projectName, serviceName, defaultDatabase, query)
	if err != nil && isUnknownRole(err) {
		return nil
	}
	return err
}

func createRoleStatement(roleName string) string {
	return fmt.Sprintf("CREATE ROLE IF NOT EXISTS %s", escape(roleName))
}

func dropRoleStatement(roleName string) string {
	return fmt.Sprintf("DROP ROLE IF EXISTS %s", escape(roleName))
}
