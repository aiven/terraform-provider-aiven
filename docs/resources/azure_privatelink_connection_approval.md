---
page_title: "aiven_azure_privatelink_connection_approval Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Approves an Azure Private Link connection to an Aiven service and assigns the IP address of its private endpoint. The service must have exactly one Private Link connection for discovery, import and writes. The active state confirms that Aiven has recorded the IP. DNS and service configuration can take longer. Set private_endpoint_id to verify which endpoint you approve. If you omit it, you can unintentionally approve another team's endpoint when it is the only one Aiven lists. A private IP address alone cannot identify the endpoint. Switching endpoints. Changing only endpoint_ip_address updates the saved connection in place. To switch to a different endpoint, remove the old private endpoint in Azure once it is safe to disconnect it. Replacing the approval alone leaves the old endpoint connected. Recreating an endpoint under the same name. Azure can reuse both the resource ID and the IP address. If the connection returns to pending-user-approval with its previous IP, Terraform can show a warning and an empty plan. The provider does not automatically reapprove the connection in this case. Replacing the approval in either case. Run avn service privatelink azure refresh --project PROJECT SERVICE once to start synchronization with Azure. Aiven may still show the previous connection as active while synchronization runs. Check avn service privatelink azure connection list --project PROJECT SERVICE until Aiven lists only the intended endpoint. If you reused the endpoint name, wait for pending-user-approval. Verify the endpoint ID and set both private_endpoint_id and endpoint_ip_address from the new endpoint, even if you previously omitted the IP address. Then replace the approval resource. For the example below, run terraform apply -replace=aiven_azure_privatelink_connection_approval.example. Destroying this resource removes it from Terraform state only. It does not revoke approval or delete the endpoint. To remove the connection, delete its private endpoint in Azure and request synchronization in Aiven. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_azure_privatelink_connection_approval (Resource)

Approves an Azure Private Link connection to an Aiven service and assigns the IP address of its private endpoint. The service must have exactly one Private Link connection for discovery, import and writes. The `active` state confirms that Aiven has recorded the IP. DNS and service configuration can take longer.

~> **Set `private_endpoint_id` to verify which endpoint you approve.** If you omit it, you can unintentionally approve another team's endpoint when it is the only one Aiven lists. A private IP address alone cannot identify the endpoint.

**Switching endpoints.** Changing only `endpoint_ip_address` updates the saved connection in place. To switch to a different endpoint, remove the old private endpoint in Azure once it is safe to disconnect it. Replacing the approval alone leaves the old endpoint connected.

**Recreating an endpoint under the same name.** Azure can reuse both the resource ID and the IP address. If the connection returns to `pending-user-approval` with its previous IP, Terraform can show a warning and an empty plan. The provider does not automatically reapprove the connection in this case.

**Replacing the approval in either case.** Run `avn service privatelink azure refresh --project PROJECT SERVICE` once to start synchronization with Azure. Aiven may still show the previous connection as `active` while synchronization runs. Check `avn service privatelink azure connection list --project PROJECT SERVICE` until Aiven lists only the intended endpoint. If you reused the endpoint name, wait for `pending-user-approval`.

Verify the endpoint ID and set both `private_endpoint_id` and `endpoint_ip_address` from the new endpoint, even if you previously omitted the IP address. Then replace the approval resource. For the example below, run `terraform apply -replace=aiven_azure_privatelink_connection_approval.example`.

Destroying this resource removes it from Terraform state only. It does not revoke approval or delete the endpoint. To remove the connection, delete its private endpoint in Azure and request synchronization in Aiven. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_static_ip" "static_ips" {
  count      = 2
  project    = var.aiven_project_id
  cloud_name = var.aiven_cloud_name
}

resource "aiven_pg" "default" {
  service_name   = "postgres"
  project        = var.aiven_project_id
  project_vpc_id = var.aiven_project_vpc_id
  cloud_name     = var.aiven_cloud_name
  plan           = var.plan
  static_ips     = [for sip in aiven_static_ip.static_ips : sip.static_ip_address_id]

  pg_user_config {
    static_ips = true
    privatelink_access {
      pg        = true
      pgbouncer = true
    }
  }
}

resource "aiven_azure_privatelink" "privatelink" {
  project      = var.aiven_project_id
  service_name = aiven_pg.default.service_name
  user_subscription_ids = [
    var.azure_subscription_id
  ]
}

resource "azurerm_private_endpoint" "endpoint" {
  name                = "postgres-endpoint"
  location            = var.azure_location
  resource_group_name = var.azure_resource_group.name
  subnet_id           = var.azure_subnet_id
  private_service_connection {
    name                           = aiven_pg.default.service_name
    private_connection_resource_id = aiven_azure_privatelink.privatelink.azure_service_id
    is_manual_connection           = true
    request_message                = aiven_pg.default.service_name
  }
}

resource "aiven_azure_privatelink_connection_approval" "example" {
  project             = var.aiven_project_id
  service_name        = aiven_pg.default.service_name
  private_endpoint_id = azurerm_private_endpoint.endpoint.id
  endpoint_ip_address = azurerm_private_endpoint.endpoint.private_service_connection[0].private_ip_address
}
```

## Schema

### Required

- `project` (String) Project name. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.

### Optional

- `endpoint_ip_address` (String) Private IPv4 address of the Azure private endpoint (RFC 1918). Required to approve and activate a connection. An active connection keeps its current IP when this field is omitted.
- `private_endpoint_id` (String) Azure private endpoint ID (case-insensitive). Use the `id` of the same `azurerm_private_endpoint` that supplies `endpoint_ip_address`. Must match pattern: `(?i)^/subscriptions/[^/]+/resourceGroups/[^/]+/providers/Microsoft\.Network/privateEndpoints/[^/]+$`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `id` (String) Resource ID composed as: `project/service_name`.
- `privatelink_connection_id` (String) Privatelink connection ID.
- `state` (String) The Aiven connection state. The Azure connection status has a separate value. The possible values are `active`, `connected`, `pending-user-approval` and `user-approved`.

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
terraform import aiven_azure_privatelink_connection_approval.example PROJECT/SERVICE_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_azure_privatelink_connection_approval.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
  }
}
```
