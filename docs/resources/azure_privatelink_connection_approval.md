---
page_title: "aiven_azure_privatelink_connection_approval Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Approves an Azure Private Link connection to an Aiven service and assigns the IP address of its private endpoint. Creation waits until the connection is active. DNS and service configuration updates may still be in progress at that point. Set private_endpoint_id to the ARM ID of the Azure private endpoint to select the connection to approve. It is required to create the resource, and to approve or activate an imported connection. Resources created with earlier provider versions keep working without it until they are recreated. Aiven discovers endpoint changes in the background, so its connection list can lag behind Azure. If you recreate an endpoint under the same name, Aiven can still list the previous connection as active when Terraform approves it. If state shows pending-user-approval afterwards, replace this resource to approve the new endpoint. Destroying this resource removes it from Terraform state only. It does not revoke approval or delete the endpoint. To remove one connection, delete its private endpoint in Azure. Deleting the parent aiven_azure_privatelink resource disconnects all of its connections. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_azure_privatelink_connection_approval (Resource)

Approves an Azure Private Link connection to an Aiven service and assigns the IP address of its private endpoint. Creation waits until the connection is `active`. DNS and service configuration updates may still be in progress at that point.

Set `private_endpoint_id` to the ARM ID of the Azure private endpoint to select the connection to approve. It is required to create the resource, and to approve or activate an imported connection. Resources created with earlier provider versions keep working without it until they are recreated.

Aiven discovers endpoint changes in the background, so its connection list can lag behind Azure. If you recreate an endpoint under the same name, Aiven can still list the previous connection as `active` when Terraform approves it. If `state` shows `pending-user-approval` afterwards, replace this resource to approve the new endpoint.

Destroying this resource removes it from Terraform state only. It does not revoke approval or delete the endpoint. To remove one connection, delete its private endpoint in Azure. Deleting the parent `aiven_azure_privatelink` resource disconnects all of its connections. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
terraform {
  required_providers {
    aiven = {
      source = "aiven/aiven"
    }
    azurerm = {
      source = "hashicorp/azurerm"
    }
  }
}

variable "azure_subscription_id" {
  type        = string
  description = "Azure subscription containing the consumer private endpoint."
}

variable "consumer_location" {
  type        = string
  description = "Azure region of the existing consumer subnet."
}

variable "consumer_resource_group_name" {
  type        = string
  description = "Resource group for the consumer private endpoint."
}

variable "consumer_subnet_id" {
  type        = string
  description = "ARM ID of the subnet for the consumer private endpoint."
}

provider "azurerm" {
  features {}
  subscription_id = var.azure_subscription_id
}

# The existing Aiven service must be in an Aiven project VPC on Azure with
# static IPs allocated and enabled. Enable privatelink_access for the service component.
resource "aiven_azure_privatelink" "example" {
  project               = "my-aiven-project"
  service_name          = "my-service"
  user_subscription_ids = [var.azure_subscription_id]
}

resource "azurerm_private_endpoint" "endpoint" {
  name                = "aiven-privatelink-endpoint"
  location            = var.consumer_location
  resource_group_name = var.consumer_resource_group_name
  subnet_id           = var.consumer_subnet_id

  private_service_connection {
    name                           = aiven_azure_privatelink.example.service_name
    private_connection_resource_id = aiven_azure_privatelink.example.azure_service_id
    is_manual_connection           = true
    request_message                = aiven_azure_privatelink.example.service_name
  }
}

resource "aiven_azure_privatelink_connection_approval" "example" {
  project             = aiven_azure_privatelink.example.project
  service_name        = aiven_azure_privatelink.example.service_name
  private_endpoint_id = azurerm_private_endpoint.endpoint.id
  endpoint_ip_address = azurerm_private_endpoint.endpoint.private_service_connection[0].private_ip_address
}
```

## Schema

### Required

- `endpoint_ip_address` (String) Private IP address of the Azure private endpoint. The connection becomes `active` once it's set. Must be a valid IPv4 address.
- `project` (String) The name of the project this resource belongs to. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) The name of the service that this resource belongs to. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.

### Optional

- `private_endpoint_id` (String) ARM resource ID of the Azure private endpoint to approve, e.g., the `id` of your `azurerm_private_endpoint`. Required to create the resource. ARM IDs are case-insensitive. Changing to a different endpoint forces recreation of the resource. Must match pattern: `(?i)^/subscriptions/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/resourceGroups/[^/[:space:]?#]+/providers/Microsoft\.Network/privateEndpoints/[^/[:space:]?#]+$`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `id` (String) Resource ID composed as: `project/service_name`.
- `privatelink_connection_id` (String) The ID of the Private Link connection.
- `state` (String) The state of the Private Link connection. The possible values are `active`, `connected`, `pending-user-approval` and `user-approved`.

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

```shell
terraform import aiven_azure_privatelink_connection_approval.example PROJECT/SERVICE_NAME
# For a service with multiple Private Link connections, run this instead:
# terraform import aiven_azure_privatelink_connection_approval.example PROJECT/SERVICE_NAME/PRIVATELINK_CONNECTION_ID

# Without PRIVATELINK_CONNECTION_ID, the service must have exactly one Private Link connection.
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_azure_privatelink_connection_approval.example
  identity = {
    project                   = "PROJECT"
    service_name              = "SERVICE_NAME"
    privatelink_connection_id = "PRIVATELINK_CONNECTION_ID" # Optional
  }
}
```
