---
page_title: "aiven_pg_user Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an Aiven for PostgreSQL® service user. The built-in admin user belongs to the service itself. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_pg_user (Resource)

Creates and manages an Aiven for PostgreSQL® service user. The built-in admin user belongs to the service itself. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_pg_user" "example" {
  project      = aiven_pg.example.project      // e.g. "my-project". Force new
  service_name = aiven_pg.example.service_name // e.g. "my-pg". Force new
  username     = "testuser"                    // Force new

  // OPTIONAL FIELDS
  password_wo          = "password123"
  password_wo_version  = 1
  pg_allow_replication = true

  /* COMPUTED FIELDS
  access_cert              = "foo"
  access_key               = "foo"
  password_encryption_type = "md5"
  type                     = "foo"
  */
}

resource "aiven_pg" "example" {
  project      = "my-project" // Force new
  service_name = "my-pg"      // Force new
  plan         = "startup-4"
}
```

## Schema

### Required

- `project` (String) Project name. Maximum length: `63`. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) The name of the service. Length must be between `1` and `64`. Changing this property forces recreation of the resource.
- `username` (String) The name of the service user for this service. Length must be between `1` and `64`. Changing this property forces recreation of the resource.

### Optional

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `password` (String, Sensitive) The password of the service user (auto-generated if not provided). The field conflicts with `password_wo`. Length must be between `8` and `256`.
- `password_wo` (String, Sensitive, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) The password of the service user (write-only, not stored in state). The field is required with `password_wo_version`. The field conflicts with `password`. Length must be between `8` and `256`.
- `password_wo_version` (Number) Version number for `password_wo`. Increment this to rotate the password. The field is required with `password_wo`. Minimum value: `1`.
- `pg_allow_replication` (Boolean) Allows replication. For the default avnadmin user this attribute is required and is always `true`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `access_cert` (String, Sensitive) Access certificate for TLS client authentication.
- `access_key` (String, Sensitive) Access key for TLS client authentication.
- `id` (String) Resource ID composed as: `project/service_name/username`.
- `password_encryption_type` (String) The password hashing algorithm used for this service user, derived from the stored password hash. `unknown` is reported when the hash is missing or uses an unrecognised format. The possible values are `md5`, `scram-sha-256` and `unknown`.
- `type` (String) The service user account type, either primary or regular.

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
terraform import aiven_pg_user.example PROJECT/SERVICE_NAME/USERNAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_pg_user.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
    username     = "USERNAME"
  }
}
```
