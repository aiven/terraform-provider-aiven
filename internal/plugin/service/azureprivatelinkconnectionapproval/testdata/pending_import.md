# `aiven_azure_privatelink_connection_approval`: pending import

Import an existing connection in `pending-user-approval`. Setting its first IP
must approve that same connection and bring it to `active` in place.

1. [Import and activate the connection](#1-import-and-activate-the-connection)
2. [Check for drift without the import block](#2-check-for-drift-without-the-import-block)
3. [Destroy](#3-destroy)

## 1. Import and activate the connection

```console
$ terraform apply
```

```hcl
import {
  to = aiven_azure_privatelink_connection_approval.test
  id = "test-project/test-service"
}

resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = "10.0.2.5"
}
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address: "" -> "10.0.2.5"
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionApproval POST /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one/approve
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionUpdate PUT /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one {"user_ip_address":"10.0.2.5"}
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
state: aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address = "10.0.2.5"
  id = "test-project/test-service"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 2. Check for drift without the import block

```console
$ terraform plan
```

```diff
-import {
-  to = aiven_azure_privatelink_connection_approval.test
-  id = "test-project/test-service"
-}
-
 resource "aiven_azure_privatelink_connection_approval" "test" {
   project             = "test-project"
   service_name        = "test-service"
   endpoint_ip_address = "10.0.2.5"
 }
```

```diff output
plan: no changes
```

## 3. Destroy

```console
$ terraform destroy
```
