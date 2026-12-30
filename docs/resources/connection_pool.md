---
page_title: "aiven_connection_pool Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages a connection pool https://aiven.io/docs/products/postgresql/concepts/pg-connection-pooling in an Aiven for PostgreSQL® service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_connection_pool (Resource)

Creates and manages a [connection pool](https://aiven.io/docs/products/postgresql/concepts/pg-connection-pooling) in an Aiven for PostgreSQL® service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_connection_pool" "example" {
  project       = aiven_pg.example.project                // e.g. "my-project". Force new
  service_name  = aiven_pg.example.service_name           // e.g. "my-pg". Force new
  pool_name     = "mypool-x-y-z"                          // Force new
  database_name = aiven_pg_database.example.database_name // e.g. "testdb". Force new

  // OPTIONAL FIELDS
  pool_mode = "transaction"
  pool_size = 10
  username  = aiven_pg_user.example.username // e.g. "testuser"

  /* COMPUTED FIELDS
  connection_uri = "foo"
  */
}

resource "aiven_pg_database" "example" {
  project       = aiven_pg.example.project      // e.g. "my-project". Force new
  service_name  = aiven_pg.example.service_name // e.g. "my-pg". Force new
  database_name = "testdb"                      // Force new
}

resource "aiven_pg_user" "example" {
  project      = aiven_pg.example.project      // e.g. "my-project". Force new
  service_name = aiven_pg.example.service_name // e.g. "my-pg". Force new
  username     = "testuser"                    // Force new
}

resource "aiven_pg" "example" {
  project      = "my-project" // Force new
  service_name = "my-pg"      // Force new
  plan         = "startup-4"
}
```

## Schema

### Required

- `database_name` (String) Service database name. Maximum length: `63`. Changing this property forces recreation of the resource.
- `pool_name` (String) PgBouncer connection pool name. Maximum length: `63`. Changing this property forces recreation of the resource.
- `project` (String) Project name. Maximum length: `63`. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Length must be between `1` and `64`. Changing this property forces recreation of the resource.

### Optional

- `pool_mode` (String) PGBouncer pool mode. The possible values are `session`, `statement` and `transaction`. The default value is `transaction`.
- `pool_size` (Number) Size of PGBouncer's PostgreSQL side connection pool. Value must be between `1` and `10000`. The default value is `10`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `username` (String) Service username. Length must be between `1` and `64`.

### Read-Only

- `connection_uri` (String, Sensitive) Connection URI for the DB pool.
- `id` (String) Resource ID composed as: `project/service_name/pool_name`.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `default` (String, Deprecated) Timeout for all operations. Deprecated, use operation-specific timeouts instead.
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_connection_pool.example PROJECT/SERVICE_NAME/POOL_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_connection_pool.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
    pool_name    = "POOL_NAME"
  }
}
```
