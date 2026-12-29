---
page_title: "aiven_organization_user_group_member Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Adds and manages users in an aiven_organization_user_group. You can add organization users and application users to groups. Organization users must be managed in the Aiven Console https://aiven.io/docs/platform/howto/manage-org-users. Application users can be created and managed using the aiven_organization_application_user resource. Groups are granted roles and permissions using the aiven_organization_permission resource.
---

# aiven_organization_user_group_member (Resource)

Adds and manages users in an `aiven_organization_user_group`. You can add organization users and application users to groups. Organization users must be [managed in the Aiven Console](https://aiven.io/docs/platform/howto/manage-org-users). Application users can be created and managed using the `aiven_organization_application_user` resource. Groups are granted roles and permissions using the `aiven_organization_permission` resource.

## Example Usage

```terraform
resource "aiven_organization_user_group_member" "example" {
  organization_id = data.aiven_organization.example.id             // e.g. "org1a23f456789". Force new
  group_id        = aiven_organization_user_group.example.group_id // e.g. "foo". Force new
  user_id         = "foo"                                          // Force new

  /* COMPUTED FIELDS
  last_activity_time = "2021-01-01T00:00:00Z"
  */
}

resource "aiven_organization_user_group" "example" {
  organization_id = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  description     = "The group of admins for the organization"
  name            = "Admin Users"
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `group_id` (String) ID of the user group. Maximum length: `36`. Changing this property forces recreation of the resource.
- `organization_id` (String) ID of an organization. Maximum length: `36`. Changing this property forces recreation of the resource.
- `user_id` (String) User ID. Changing this property forces recreation of the resource.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `id` (String) Resource ID composed as: `organization_id/group_id/user_id`.
- `last_activity_time` (String) Last Activity Time.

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
terraform import aiven_organization_user_group_member.example ORGANIZATION_ID/GROUP_ID/USER_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organization_user_group_member.example
  identity = {
    organization_id = "ORGANIZATION_ID"
    group_id        = "GROUP_ID"
    user_id         = "USER_ID"
  }
}
```
