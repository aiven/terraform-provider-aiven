# `aiven_azure_privatelink_connection_approval`: change an active IP

Import an active connection and change only its IP. SDKv2 stops before the
update because it waits for an active connection to become connected.

1. [Import an active connection](#1-import-an-active-connection)
2. [Change the private IP in place](#2-change-the-private-ip-in-place)
3. [Check whether the IP still needs to change](#3-check-whether-the-ip-still-needs-to-change)
4. [Forget the approval](#4-forget-the-approval)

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
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
error: unexpected state 'active', wanted target 'connected'
```

## 3. Check whether the IP still needs to change

The same configuration is explicit because a failed apply leaves the last successful configuration in the script.

```console
$ terraform plan
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = "10.0.2.5"
}
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address: "10.0.2.4" -> "10.0.2.5"
```

## 4. Forget the approval

```console
$ terraform destroy
```
