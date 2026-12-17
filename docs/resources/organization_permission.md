---
page_title: "aiven_organization_permission Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Grants roles and permissions https://aiven.io/docs/platform/concepts/permissions to a principal for a resource. Permissions can be granted at the organization, organizational unit, and project level. Unit-level permissions aren't shown in the Aiven Console. To assign permissions to multiple users and groups on the same combination of organization ID, resource ID and resource type, don't use multiple aiven_organization_permission resources. Use one permissions block per user or group, with all their permissions in that block. This resource replaces all direct grants on the target. Removing it revokes all direct grants. If a write or the following refresh fails, verify the permissions before retrying. Import any existing grants you intend to manage. Do not use the aiven_project_user or aiven_organization_group_project resources with this resource. By default, Aiven Terraform Provider validates whether the resource already exists in the Aiven API. This validation prevents you from managing permissions for a specific resource using multiple aiven_organization_permission resources, which leads to overwrites and conflicts. In case of a conflict, you can import the resource using the terraform import command to continue managing it. Alternatively, you can disable this validation by setting the AIVEN_ORGANIZATION_PERMISSION_VALIDATE_CONFLICT environment variable to false, which will cause Terraform to override the remote state.
---

# aiven_organization_permission (Resource)

Grants [roles and permissions](https://aiven.io/docs/platform/concepts/permissions) to a principal for a resource. Permissions can be granted at the organization, organizational unit, and project level. Unit-level permissions aren't shown in the Aiven Console.

To assign permissions to multiple users and groups on the same combination of organization ID, resource ID and resource type, don't use multiple `aiven_organization_permission` resources. Use one permissions block per user or group, with all their permissions in that block.

This resource replaces all direct grants on the target. Removing it revokes all direct grants. If a write or the following refresh fails, verify the permissions before retrying. Import any existing grants you intend to manage.

**Do not use the `aiven_project_user` or `aiven_organization_group_project` resources with this resource**.

By default, Aiven Terraform Provider validates whether the resource already exists in the Aiven API. This validation prevents you from managing permissions for a specific resource using multiple `aiven_organization_permission` resources, which leads to overwrites and conflicts. In case of a conflict, you can import the resource using the `terraform import` command to continue managing it. Alternatively, you can disable this validation by setting the `AIVEN_ORGANIZATION_PERMISSION_VALIDATE_CONFLICT` environment variable to `false`, which will cause Terraform to override the remote state.

## Example Usage

```terraform
resource "aiven_organization_permission" "example" {
  organization_id = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  resource_type   = "organization"                     // Force new
  resource_id     = "foo"                              // Force new
  permissions {
    principal_id   = "u12345"
    permissions    = ["read_only"]
    principal_type = "user"

    /* COMPUTED FIELDS
    create_time = "2021-01-01T00:00:00Z"
    update_time = "2021-01-01T00:00:00Z"
    */
  }
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `organization_id` (String) ID of an organization. Changing this property forces recreation of the resource.
- `permissions` (Block Set) List of roles to set (see [below for nested schema](#nestedblock--permissions))
- `resource_id` (String) The ID of the organization, unit, or project to grant permissions for. The project ID is the name of the project. Changing this property forces recreation of the resource.
- `resource_type` (String) Resource type. The possible values are `organization`, `organization_unit` and `project`. Changing this property forces recreation of the resource.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `id` (String) Resource ID composed as: `organization_id/resource_type/resource_id`.

<a id="nestedblock--permissions"></a>
### Nested Schema for `permissions`

Required:

- `permissions` (Set of String) List of [roles and permissions](https://aiven.io/docs/platform/concepts/permissions) to grant. The possible values are `admin`, `application:access:connect`, `developer`, `operator`, `organization:app_users:write`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`, `organization:event_logs:read`, `organization:groups:read`, `organization:groups:write`, `organization:networking:read`, `organization:networking:write`, `organization:projects:write`, `organization:sustainability:read`, `organization:users:read`, `organization:users:write`, `project:ai_gateway_keys:read`, `project:ai_gateway_keys:write`, `project:audit_logs:read`, `project:event_logs:read`, `project:integrations:read`, `project:integrations:write`, `project:networking:read`, `project:networking:write`, `project:permissions:read`, `project:services:read`, `project:services:write`, `read_only`, `role:organization:admin`, `role:project:admin`, `role:project:manager`, `role:project:read`, `role:services:maintenance`, `role:services:recover`, `service:configuration:write`, `service:data:write`, `service:logs:read`, `service:metrics:read`, `service:secrets:read` and `service:users:write`.
- `principal_id` (String) ID of the user or group to grant permissions to. Only active users who have accepted an [invite](https://aiven.io/docs/platform/howto/manage-org-users) to join the organization can be granted permissions.
- `principal_type` (String) An enumeration. The possible values are `user` and `user_group`.

Read-Only:

- `create_time` (String) Create Time.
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
terraform import aiven_organization_permission.example ORGANIZATION_ID/RESOURCE_TYPE/RESOURCE_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organization_permission.example
  identity = {
    organization_id = "ORGANIZATION_ID"
    resource_type   = "RESOURCE_TYPE"
    resource_id     = "RESOURCE_ID"
  }
}
```
