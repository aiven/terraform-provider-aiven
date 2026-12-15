# `aiven_azure_privatelink_connection_approval`: change an active IP

Import an active connection and change its IP without approving it again.

1. [Import an active connection](#1-import-an-active-connection)
2. [Change the private IP in place](#2-change-the-private-ip-in-place)
3. [Forget the approval](#3-forget-the-approval)

## 1. Import an active connection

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
  endpoint_ip_address = "10.0.2.4"
}
```

```diff output
plan: no changes
state: aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address = "10.0.2.4"
  id = "test-project/test-service"
  private_endpoint_id = "${aiven_endpoint_id}"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 2. Change the private IP in place

```console
$ terraform apply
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
-  endpoint_ip_address = "10.0.2.4"
+  endpoint_ip_address = "10.0.2.5"
 }
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address: "10.0.2.4" -> "10.0.2.5"
  state: "active" -> (known after apply)
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionUpdate PUT /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one {"user_ip_address":"10.0.2.5"}
state: aiven_azure_privatelink_connection_approval.test
- endpoint_ip_address = "10.0.2.4"
+ endpoint_ip_address = "10.0.2.5"
```

## 3. Forget the approval

```console
$ terraform destroy
```
