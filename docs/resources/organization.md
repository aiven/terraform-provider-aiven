---
page_title: "aiven_organization Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an organization https://aiven.io/docs/platform/concepts/orgs-units-projects.
---

# aiven_organization (Resource)

Creates and manages an [organization](https://aiven.io/docs/platform/concepts/orgs-units-projects).

## Example Usage

```terraform
resource "aiven_organization" "example" {
  name = "Aiven Ltd"

  /* COMPUTED FIELDS
  id          = "org1a23f456789"
  create_time = "2021-01-01T00:00:00Z"
  update_time = "2021-01-01T00:00:00Z"
  */
}
```

## Schema

### Required

- `name` (String) Name of the organization. Maximum length: `83`.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `create_time` (String) Timestamp in ISO 8601 format, always in UTC.
- `id` (String) Organization ID.
- `tenant_id` (String, Deprecated) Tenant identifier. **Deprecated**: This field is deprecated and will be removed in the next major release.
- `update_time` (String) Timestamp in ISO 8601 format, always in UTC.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_organization.example ORGANIZATION_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organization.example
  identity = {
    id = "ORGANIZATION_ID"
  }
}
```
