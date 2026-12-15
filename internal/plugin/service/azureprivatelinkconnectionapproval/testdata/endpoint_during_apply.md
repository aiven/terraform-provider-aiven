# `aiven_azure_privatelink_connection_approval`: endpoint ID known during apply

The IP stays the same while the new ARM ID is unknown during planning.
Terraform must reject the update when the ID resolves to another endpoint.

1. [Discover the active endpoint](#1-discover-the-active-endpoint)
2. [Reject a different endpoint once the ID is known](#2-reject-a-different-endpoint-once-the-id-is-known)
3. [Destroy](#3-destroy)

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

## 2. Reject a different endpoint once the ID is known

```console
$ terraform apply
```

```diff
 resource "aiven_azure_privatelink_connection_approval" "test" {
   project             = "test-project"
   service_name        = "test-service"
+  private_endpoint_id = terraform_data.endpoint.output
   endpoint_ip_address = "10.0.2.4"
 }
+
+resource "terraform_data" "endpoint" {
+  input = "${endpoint_id}-other"
+}
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  private_endpoint_id: "${endpoint_id}" -> (known after apply)
  state: "active" -> (known after apply)
plan: + create terraform_data.endpoint
error: private_endpoint_id does not match the saved Azure Private Link connection
```

## 3. Destroy

```console
$ terraform destroy
```
