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
