---
page_title: "aiven_organization_address Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an organization address.
---

# aiven_organization_address (Resource)

Creates and manages an organization address.

## Example Usage

```terraform
resource "aiven_organization_address" "example" {
  organization_id = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  address_lines   = ["Street 1", "Street 2"]
  city            = "Helsinki"
  country_code    = "FI"
  name            = "Aiven Oy"

  // OPTIONAL FIELDS
  state    = "foo"
  zip_code = "01234"

  /* COMPUTED FIELDS
  address_id  = "foo"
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

- `address_lines` (List of String) Address lines.
- `city` (String) City. Maximum length: `50`.
- `country_code` (String) Country Code. Maximum length: `2`.
- `name` (String) Name. Length must be between `1` and `83`.
- `organization_id` (String) ID of an organization. Maximum length: `36`. Changing this property forces recreation of the resource.

### Optional

- `state` (String) State. Maximum length: `30`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `zip_code` (String) Zip Code. Maximum length: `36`.

### Read-Only

- `address_id` (String) Address ID.
- `create_time` (String) Create Time.
- `id` (String) Resource ID composed as: `organization_id/address_id`.
- `update_time` (String) Update Time.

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
terraform import aiven_organization_address.example ORGANIZATION_ID/ADDRESS_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organization_address.example
  identity = {
    organization_id = "ORGANIZATION_ID"
    address_id      = "ADDRESS_ID"
  }
}
```
