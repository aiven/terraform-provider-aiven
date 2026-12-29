---
page_title: "aiven_azure_vpc_peering_connection Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an Azure VPC peering connection with an Aiven VPC. Configure either vpc_id or both project and project_vpc_id to select the Aiven VPC. The import ID does not include the resource group. Import requires a unique subscription and VNet name among the Aiven VPC's peering connections, even when peer_resource_group is configured. If creation succeeds but the readiness check fails, Terraform keeps the connection in state for replacement. To retry with the same peer identifiers, use destroy-before-create for the recovery apply. With create_before_destroy, the existing connection prevents creation of its replacement. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_azure_vpc_peering_connection (Resource)

Creates and manages an Azure VPC peering connection with an Aiven VPC. Configure either `vpc_id` or both `project` and `project_vpc_id` to select the Aiven VPC.

The import ID does not include the resource group. Import requires a unique subscription and VNet name among the Aiven VPC's peering connections, even when `peer_resource_group` is configured.

If creation succeeds but the readiness check fails, Terraform keeps the connection in state for replacement. To retry with the same peer identifiers, use destroy-before-create for the recovery apply. With `create_before_destroy`, the existing connection prevents creation of its replacement. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_azure_vpc_peering_connection" "example" {
  project               = "my-project"
  project_vpc_id        = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  azure_subscription_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d" // Force new
  vnet_name             = "my-vnet" // Force new
  peer_azure_app_id     = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d" // Force new
  peer_azure_tenant_id  = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d" // Force new
  peer_resource_group   = "my-resource-group" // Force new

  /* COMPUTED FIELDS
  peering_connection_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  create_time           = "2021-01-01T00:00:00Z"
  state                 = "ACTIVE"
  state_info = {
    foo = "foo"
  }
  */
}
```

## Schema

### Required

- `azure_subscription_id` (String) The ID of the Azure subscription in UUID4 format. Must match pattern: `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`. Changing this property forces recreation of the resource.
- `peer_azure_app_id` (String) Azure app registration id in UUID4 form that is allowed to create a peering to the peer vnet. Must match pattern: `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`. Changing this property forces recreation of the resource.
- `peer_azure_tenant_id` (String) Azure tenant id in UUID4 form. Must match pattern: `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`. Changing this property forces recreation of the resource.
- `peer_resource_group` (String) Azure resource group name of the peered VPC. Maximum length: `1024`. Must match pattern: `^[a-z0-9_.()-]{0,89}[a-z0-9_()-]$`. Changing this property forces recreation of the resource.
- `vnet_name` (String) The name of the Azure VNet. Maximum length: `1024`. Must match pattern: `^[a-z0-9][a-z0-9_.-]{0,62}[a-z0-9]$`. Changing this property forces recreation of the resource.

### Optional

- `project` (String) The name of the project the Aiven VPC belongs to. The Aiven VPC can't be changed after creation. A change forces recreation of the resource. The field is required with `project_vpc_id`. Maximum length: `63`. Must match pattern: `^[a-zA-Z0-9_-]*$`.
- `project_vpc_id` (String) The ID of the Aiven VPC. The Aiven VPC can't be changed after creation. A change forces recreation of the resource. The field is required with `project`. The field conflicts with `vpc_id`. Must be a valid UUID. Must match pattern: `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `vpc_id` (String, Deprecated) The ID of the Aiven VPC, in the `PROJECT/PROJECT_VPC_ID` format. The Aiven VPC can't be changed after creation. A change forces recreation of the resource; switching to `project` and `project_vpc_id` of the same VPC doesn't, unless their values are unknown until apply, so check the plan. Exactly one of the fields must be specified: `project` or `vpc_id`. Must match pattern: `^[^/]*/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`. **Deprecated**: This attribute is deprecated and will be removed in a future version. Use `project` and `project_vpc_id` instead.

### Read-Only

- `create_time` (String) VPC peering connection creation timestamp. Re-creating a connection updates this timestamp even when its ID stays the same.
- `id` (String) Resource ID composed as: `project/project_vpc_id/azure_subscription_id/vnet_name`.
- `peering_connection_id` (String) Legacy attribute retained for state compatibility. It is not populated by the Project VPC API.
- `state` (String) Project VPC peering connection state. The possible values are `ACTIVE`, `APPROVED`, `APPROVED_PEER_REQUESTED`, `DELETED`, `DELETED_BY_PEER`, `DELETING`, `ERROR`, `INVALID_SPECIFICATION`, `PENDING_PEER` and `REJECTED_BY_PEER`.
- `state_info` (Map of String) State-specific help or error information.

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
terraform import aiven_azure_vpc_peering_connection.example PROJECT/PROJECT_VPC_ID/AZURE_SUBSCRIPTION_ID/VNET_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_azure_vpc_peering_connection.example
  identity = {
    project               = "PROJECT"
    project_vpc_id        = "PROJECT_VPC_ID"
    azure_subscription_id = "AZURE_SUBSCRIPTION_ID"
    vnet_name             = "VNET_NAME"
  }
}
```
