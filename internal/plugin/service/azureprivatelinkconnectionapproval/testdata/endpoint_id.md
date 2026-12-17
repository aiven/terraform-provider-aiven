# `aiven_azure_privatelink_connection_approval`: endpoint identity

Terraform discovers the ARM ID when the configuration omits it. Adding the same
ID in lowercase should change only its spelling in state. Switching to another
endpoint requires replacing the approval.

1. [Discover the active endpoint](#1-discover-the-active-endpoint)
2. [Keep the same connection when only the spelling changes](#2-keep-the-same-connection-when-only-the-spelling-changes)
3. [Reject a different endpoint](#3-reject-a-different-endpoint)
4. [Destroy](#4-destroy)

## 1. Discover the active endpoint

```console
$ terraform apply
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = "10.0.2.4"
}
```

```diff output
plan: + create aiven_azure_privatelink_connection_approval.test
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
state: aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address = "10.0.2.4"
  id = "test-project/test-service"
  private_endpoint_id = "${endpoint_id}"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 2. Keep the same connection when only the spelling changes

```console
$ terraform apply
```

```diff
 resource "aiven_azure_privatelink_connection_approval" "test" {
   project             = "test-project"
   service_name        = "test-service"
+  private_endpoint_id = lower("${endpoint_id}")
   endpoint_ip_address = "10.0.2.4"
 }
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  private_endpoint_id: "${endpoint_id}" -> "${lowercase_id}"
  state: "active" -> (known after apply)
state: aiven_azure_privatelink_connection_approval.test
- private_endpoint_id = "${endpoint_id}"
+ private_endpoint_id = "${lowercase_id}"
```

## 3. Reject a different endpoint

```console
$ terraform apply
```

```diff
 resource "aiven_azure_privatelink_connection_approval" "test" {
   project             = "test-project"
   service_name        = "test-service"
-  private_endpoint_id = lower("${endpoint_id}")
+  private_endpoint_id = "${endpoint_id}-other"
   endpoint_ip_address = "10.0.2.4"
 }
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  private_endpoint_id: "${lowercase_id}" -> "${endpoint_id}-other"
  state: "active" -> (known after apply)
error: private_endpoint_id does not match the saved Azure Private Link connection
```

## 4. Destroy

```console
$ terraform destroy
```
