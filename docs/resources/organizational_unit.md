---
page_title: "aiven_organizational_unit Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an organizational unit https://aiven.io/docs/platform/concepts/orgs-units-projects in an Aiven organization.
---

# aiven_organizational_unit (Resource)

Creates and manages an [organizational unit](https://aiven.io/docs/platform/concepts/orgs-units-projects) in an Aiven organization.

## Example Usage

```terraform
resource "aiven_organizational_unit" "example" {
  parent_id = data.aiven_organization.example.id // e.g. "a22ba494e096"
  name      = "Aiven Ltd"

  /* COMPUTED FIELDS
  id          = "foo"
  tenant_id   = "foo"
  create_time = "2021-01-01T00:00:00Z"
  update_time = "2021-01-01T00:00:00Z"
  */
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `name` (String) The name of the organizational unit. Maximum length: `83`.
- `parent_id` (String) The ID of the organization that the unit is created in. Maximum length: `36`.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `create_time` (String) Timestamp in ISO 8601 format, always in UTC.
- `id` (String) The ID of this resource.
- `tenant_id` (String) Tenant identifier.
- `update_time` (String) Timestamp in ISO 8601 format, always in UTC.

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
terraform import aiven_organizational_unit.example ORGANIZATIONAL_UNIT_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organizational_unit.example
  identity = {
    id = "ORGANIZATIONAL_UNIT_ID"
  }
}
```
