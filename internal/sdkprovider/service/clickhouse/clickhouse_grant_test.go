package clickhouse_test

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/applicationuser"
	"github.com/aiven/go-client-codegen/handler/organization"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
	clickhouse2 "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/clickhouse"
)

func TestAccAivenClickhouseGrant(t *testing.T) {
	serviceName := acc.RandName("ch")
	projectName := acc.ProjectName()

	baseConfig := fmt.Sprintf(`
resource "aiven_clickhouse" "bar" {
  project                 = "%s"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-8"
  service_name            = "%s"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  clickhouse_user_config {
    clickhouse_version = "25.8"
  }
}

resource "aiven_clickhouse_database" "testdb" {
  project      = aiven_clickhouse.bar.project
  service_name = aiven_clickhouse.bar.service_name
  name         = "test-db"
}

resource "aiven_clickhouse_role" "foo-role" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = "foo-role"
}

resource "aiven_clickhouse_user" "foo-user" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  username     = "foo-user"
}`, projectName, serviceName)

	bothGrantsConfig := baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege  = "INSERT"
    database   = aiven_clickhouse_database.testdb.name
    table      = "test-table"
    column     = "test-column"
    with_grant = true
  }

  privilege_grant {
    privilege = "CREATE TEMPORARY TABLE"
    database  = "*"
  }
}

resource "aiven_clickhouse_grant" "foo-user-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  user         = aiven_clickhouse_user.foo-user.username

  privilege_grant {
    privilege  = "SELECT"
    database   = aiven_clickhouse_database.testdb.name
    with_grant = true
  }

  role_grant {
    role = aiven_clickhouse_role.foo-role.role
  }
}`

	// newClient returns a client whose token has only these permissions on the project
	orgID := acc.OrganizationID()
	newClient := func(permissions ...string) avngen.Client {
		ctx := context.Background()
		admin, err := acc.GetTestGenAivenClient()
		require.NoError(t, err)
		user, err := admin.ApplicationUserCreate(
			ctx,
			orgID,
			&applicationuser.ApplicationUserCreateIn{Name: acc.RandName("ch-grant-reader")},
		)
		require.NoError(t, err)
		t.Cleanup(func() {
			assert.NoError(t, admin.ApplicationUserDelete(context.Background(), orgID, user.UserId))
		})
		grants := []organization.PermissionIn{{
			Permissions:   permissions,
			PrincipalId:   user.UserId,
			PrincipalType: organization.PrincipalTypeUser,
		}}
		err = admin.PermissionsUpdate(
			ctx,
			orgID,
			organization.ResourceTypeProject,
			projectName,
			&organization.PermissionsUpdateIn{
				Operation:   organization.OperationTypeGrant,
				Permissions: grants,
			},
		)
		require.NoError(t, err)
		t.Cleanup(func() {
			err := admin.PermissionsUpdate(
				context.Background(),
				orgID,
				organization.ResourceTypeProject,
				projectName,
				&organization.PermissionsUpdateIn{
					Operation:   organization.OperationTypeRevoke,
					Permissions: grants,
				},
			)
			assert.NoError(t, err)
		})
		token, err := admin.ApplicationUserAccessTokenCreate(
			ctx,
			orgID,
			user.UserId,
			&applicationuser.ApplicationUserAccessTokenCreateIn{
				Description:   "Terraform acceptance tests",
				MaxAgeSeconds: lo.ToPtr(3600),
			},
		)
		require.NoError(t, err)
		client, err := avngen.NewClient(avngen.TokenOpt(token.FullToken))
		require.NoError(t, err)
		return client
	}
	var readers map[string]avngen.Client

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAivenClickhouseGrantResourceDestroy,
		Steps: []resource.TestStep{
			{
				// Step 1: Test role grant with a single privilege
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "INSERT"
    database  = aiven_clickhouse_database.testdb.name
    table     = "test-table"
    column    = "test-column"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "INSERT",
							"database":  "test-db",
							"table":     "test-table",
							"column":    "test-column",
						},
					),
				),
			},
			{
				// Step 2: Test case sensitivity with privilege names. The correct privilege name is "dictGet"
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "DICTGET"
    database  = "default"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "DICTGET", // the privilege name is stored as is
							"database":  "default",
						},
					),
				),
			},
			{
				// Step 3: Test case sensitivity with privilege names. The correct privilege name is "dictGet"
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "dictGet"
    database  = "default"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "dictGet", // the privilege name is stored as is
							"database":  "default",
						},
					),
				),
			},
			{
				// Step 4: Test privileges with asterisk (*)
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "CREATE TEMPORARY TABLE"
    database  = "*"
  }

  privilege_grant {
    privilege = "DROP FUNCTION"
    database  = "*"
  }

  # Note: Since ClickHouse 25.7 the S3 privilege is a deprecated alias stored as READ and WRITE.
  # READ/WRITE ON * cannot be granted here because avnadmin lacks READ ON * WITH GRANT OPTION
  # (and the required per-source grants, e.g. READ ON S3), so we skip exercising those grants.

  privilege_grant {
    privilege = "INSERT"
    database  = aiven_clickhouse_database.testdb.name
    table     = "*"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "CREATE TEMPORARY TABLE",
							"database":  "*",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "DROP FUNCTION",
							"database":  "*",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "INSERT",
							"database":  "test-db",
							"table":     "*",
						},
					),
				),
			},
			{
				// Step 5: Clickhouse allows having a table name as asterisk (*)
				// So this scenario grants SELECT privilege only on one table with name "*", not all tables in the database
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "SELECT"
    database  = "default"
    table     = "*"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "SELECT",
							"database":  "default",
							"table":     "*",
						},
					),
				),
			},
			{
				// Step 6: This test case is to check the error when using asterisk (*) for both database and table
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-role-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  role         = aiven_clickhouse_role.foo-role.role

  privilege_grant {
    privilege = "SELECT"
    database  = "*"
    table     = "*"
  }
}`,
				ExpectError: regexp.MustCompile("DB::Exception: Syntax error.*`\\*`"),
			},
			{
				// Step 7: Test user grant with role
				Config: baseConfig + `
resource "aiven_clickhouse_grant" "foo-user-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  user         = aiven_clickhouse_user.foo-user.username

  role_grant {
    role = aiven_clickhouse_role.foo-role.role
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"aiven_clickhouse_grant.foo-user-grant",
						"user",
						"foo-user",
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-user-grant",
						"role_grant.*",
						map[string]string{
							"role": "foo-role",
						},
					),
				),
			},
			{
				// Step 8: Test both role grant and user grant together
				Config: bothGrantsConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege":  "INSERT",
							"database":   "test-db",
							"table":      "test-table",
							"column":     "test-column",
							"with_grant": "true",
						},
					),
					resource.TestCheckResourceAttr(
						"aiven_clickhouse_grant.foo-user-grant",
						"user",
						"foo-user",
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-user-grant",
						"role_grant.*",
						map[string]string{
							"role": "foo-role",
						},
					),
				),
			},
			{
				// Step 9: Test import of role grant
				ResourceName:      "aiven_clickhouse_grant.foo-role-grant",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Step 10: Test import of user grant
				ResourceName:      "aiven_clickhouse_grant.foo-user-grant",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Step 11: Read with tokens that have only some permissions on the project:
				// read_only uses the list endpoints. service:data:write with
				// service:secrets:read can't list users and reads the user's grants with SQL.
				// Calls the read functions directly: the provider keeps one client per
				// process, so an aliased provider with these tokens is ignored in tests.
				// Creating the tokens requires AIVEN_ORGANIZATION_ID
				Config: bothGrantsConfig,
				SkipFunc: func() (bool, error) {
					return orgID == "", nil
				},
				PreConfig: func() {
					if orgID == "" {
						return
					}
					readers = map[string]avngen.Client{
						"read_only": newClient("read_only"),
						"service:data:write, service:secrets:read": newClient("service:data:write", "service:secrets:read"),
					}
				},
				Check: func(_ *terraform.State) error {
					ctx := context.Background()
					role := clickhouse2.Grantee{Role: "foo-role"}
					user := clickhouse2.Grantee{User: "foo-user"}
					wantRolePrivileges := []clickhouse2.PrivilegeGrant{
						{
							Grantee:   role,
							Database:  "test-db",
							Table:     "test-table",
							Column:    "test-column",
							Privilege: "INSERT",
							WithGrant: true,
						},
						{
							Grantee:   role,
							Database:  "*",
							Privilege: "CREATE TEMPORARY TABLE",
						},
					}
					wantUserPrivileges := []clickhouse2.PrivilegeGrant{
						{
							Grantee:   user,
							Database:  "test-db",
							Privilege: "SELECT",
							WithGrant: true,
						},
					}
					wantUserRoles := []clickhouse2.RoleGrant{{Grantee: user, Role: "foo-role"}}

					for permission, client := range readers {
						exists, err := clickhouse2.RoleExists(ctx, client, projectName, serviceName, "foo-role")
						if err != nil {
							return fmt.Errorf("%s: RoleExists: %w", permission, err)
						}
						if !exists {
							return fmt.Errorf("%s: role foo-role not found", permission)
						}

						privileges, _, err := clickhouse2.ReadGrants(ctx, client, projectName, serviceName, role)
						if err != nil {
							return fmt.Errorf("%s: ReadGrants role: %w", permission, err)
						}
						for _, want := range wantRolePrivileges {
							if !slices.Contains(privileges, want) {
								return fmt.Errorf("%s: missing %+v in %+v", permission, want, privileges)
							}
						}

						privileges, roles, err := clickhouse2.ReadGrants(ctx, client, projectName, serviceName, user)
						if err != nil {
							return fmt.Errorf("%s: ReadGrants user: %w", permission, err)
						}
						if !slices.Equal(privileges, wantUserPrivileges) || !slices.Equal(roles, wantUserRoles) {
							return fmt.Errorf(
								"%s: user grants: got %+v %+v, want %+v %+v",
								permission,
								privileges,
								roles,
								wantUserPrivileges,
								wantUserRoles,
							)
						}
					}
					return nil
				},
			},
			{
				// Step 12: Grants revoked outside Terraform are granted again
				PreConfig: func() {
					ctx := context.Background()
					c := acc.GetTestAivenClient()
					require.NoError(
						t,
						clickhouse2.RevokeRoleGrant(
							ctx,
							c,
							projectName,
							serviceName,
							clickhouse2.RoleGrant{
								Grantee: clickhouse2.Grantee{User: "foo-user"},
								Role:    "foo-role",
							},
						),
					)
					require.NoError(
						t,
						clickhouse2.RevokePrivilegeGrant(
							ctx,
							c,
							projectName,
							serviceName,
							clickhouse2.PrivilegeGrant{
								Grantee:   clickhouse2.Grantee{Role: "foo-role"},
								Database:  "*",
								Privilege: "CREATE TEMPORARY TABLE",
							},
						),
					)
				},
				Config: bothGrantsConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(
							"aiven_clickhouse_grant.foo-role-grant",
							plancheck.ResourceActionReplace,
						),
						plancheck.ExpectResourceAction(
							"aiven_clickhouse_grant.foo-user-grant",
							plancheck.ResourceActionReplace,
						),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-role-grant",
						"privilege_grant.*",
						map[string]string{
							"privilege": "CREATE TEMPORARY TABLE",
							"database":  "*",
						},
					),
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo-user-grant",
						"role_grant.*",
						map[string]string{
							"role": "foo-role",
						},
					),
				),
			},
		},
	})
}

// TestAccAivenClickhouseGrantRole demonstrates the creation of a ClickHouse grant for a role
// with overlapping privileges. It leads to non-empty plan output.
func TestAccAivenClickhouseOverlappingGrants(t *testing.T) {
	serviceName := acc.RandName("ch")
	projectName := acc.ProjectName()

	baseConfig := fmt.Sprintf(`
resource "aiven_clickhouse" "bar" {
  project                 = "%s"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-8"
  service_name            = "%s"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}

resource "aiven_clickhouse_database" "testdb" {
  project      = aiven_clickhouse.bar.project
  service_name = aiven_clickhouse.bar.service_name
  name         = "test-db"
}

resource "aiven_clickhouse_user" "foo-user" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project
  username     = "foo-user"
}

variable "database_privileges_list" {
  description = "List of privileges to grant on the main database"
  type        = list(string)
  default = [
    "SELECT",
    "INSERT",
    "DELETE", # overlapping with ALTER DELETE
    "ALTER UPDATE",
    "ALTER VIEW",
    "ALTER INDEX",
    "ALTER DELETE",
    "ALTER ADD PROJECTION", # overlapping with ALTER PROJECTION
    "ALTER COLUMN",
    "ALTER CONSTRAINT",
    "ALTER FETCH PARTITION",
    "ALTER MATERIALIZE TTL",
    "ALTER MOVE PARTITION",
    "ALTER SETTINGS",
    "ALTER TTL",
    "ALTER MODIFY COMMENT",
    "ALTER PROJECTION",
    "CREATE TABLE",
    "CREATE VIEW",
    "CREATE DICTIONARY",
    "DROP TABLE",
    "DROP VIEW",
    "DROP DICTIONARY",
    "dictGet",
    "TRUNCATE",
    "SHOW"
  ]
}

resource "aiven_clickhouse_grant" "foo" {
  project      = aiven_clickhouse.bar.project
  service_name = aiven_clickhouse.bar.service_name
  user         = aiven_clickhouse_user.foo-user.username

  # Dynamically grant privileges from the list to main_db
  dynamic "privilege_grant" {
    for_each = toset(var.database_privileges_list)
    content {
      privilege = privilege_grant.value
      database  = aiven_clickhouse_database.testdb.name
    }
  }

  # Privileges on all databases ("*")
  privilege_grant {
    privilege = "CREATE TEMPORARY TABLE"
    database  = "*"
  }

  privilege_grant {
    privilege = "CREATE FUNCTION"
    database  = "*"
  }

  privilege_grant {
    privilege = "DROP FUNCTION"
    database  = "*"
  }

  privilege_grant {
    privilege = "POSTGRES"
    database  = "*"
  }
}
`, projectName, serviceName)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckAivenClickhouseGrantResourceDestroy,
		Steps: []resource.TestStep{
			{
				Config: baseConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckTypeSetElemNestedAttrs(
						"aiven_clickhouse_grant.foo",
						"privilege_grant.*",
						map[string]string{
							"privilege": "SELECT",
							"database":  "test-db",
						},
					),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccAivenClickhouseGrantInvalid tests the case where neither user nor role is specified in the grant.
// This should fail with an error.
func TestAccAivenClickhouseGrantInvalid(t *testing.T) {
	serviceName := acc.RandName("ch")
	projectName := acc.ProjectName()

	invalidManifest := fmt.Sprintf(`
resource "aiven_clickhouse" "bar" {
  project                 = "%s"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-8"
  service_name            = "%s"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}

resource "aiven_clickhouse_database" "testdb" {
  project      = aiven_clickhouse.bar.project
  service_name = aiven_clickhouse.bar.service_name
  name         = "test-db"
}

resource "aiven_clickhouse_grant" "invalid-grant" {
  service_name = aiven_clickhouse.bar.service_name
  project      = aiven_clickhouse.bar.project

  privilege_grant {
    privilege = "SELECT"
    database  = aiven_clickhouse_database.testdb.name
  }
}`, projectName, serviceName)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { acc.TestAccPreCheck(t) },
		ProtoV6ProviderFactories: acc.TestProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Test that attempting to create a grant without specifying user or role fails
				Config:      invalidManifest,
				ExpectError: regexp.MustCompile(`"(?:user|role)": one of ` + "`" + `role,user` + "`" + ` must be specified`),
			},
		},
	})
}

func testAccCheckAivenClickhouseGrantResourceDestroy(s *terraform.State) error {
	c, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}

	ctx := context.Background()

	// loop through the resources in state, verifying each aiven_clickhouse_role is destroyed
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "aiven_clickhouse_grant" {
			continue
		}

		projectName, serviceName, granteeType, granteeName, err := schemautil.SplitResourceID4(rs.Primary.ID)
		if err != nil {
			return err
		}

		grantee := clickhouse2.Grantee{}
		switch granteeType {
		case clickhouse2.GranteeTypeRole:
			grantee.Role = granteeName
		case clickhouse2.GranteeTypeUser:
			grantee.User = granteeName
		}

		privilegeGrants, roleGrants, err := clickhouse2.ReadGrants(ctx, c, projectName, serviceName, grantee)
		if avngen.IsNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("unable to check if grants for '%s' still exist: %w", granteeName, err)
		}
		if len(privilegeGrants) > 0 || len(roleGrants) > 0 {
			return fmt.Errorf("'%s' still has grants", granteeName)
		}
	}
	return nil
}
