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
