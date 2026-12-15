# `aiven_azure_privatelink_connection_approval`: lifecycle

Both the ARM ID and the private IP come from another resource. When only the
IP changes, both outputs become unknown. Terraform must keep the same connection.

1. [Approve the endpoint](#1-approve-the-endpoint)
2. [Check for drift](#2-check-for-drift)
3. [Change the private IP in place](#3-change-the-private-ip-in-place)
4. [Import by project and service](#4-import-by-project-and-service)
5. [Forget the approval without revoking it](#5-forget-the-approval-without-revoking-it)

## 1. Approve the endpoint

```console
$ terraform apply
```

```hcl
resource "terraform_data" "endpoint" {
  input = {
    id = "${endpoint_id}"
    ip = "10.0.2.4"
  }
}

resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  private_endpoint_id = terraform_data.endpoint.output.id
  endpoint_ip_address = terraform_data.endpoint.output.ip
}
```

```diff output
plan: + create aiven_azure_privatelink_connection_approval.test
plan: + create terraform_data.endpoint
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionApproval POST /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one/approve
api: ServicePrivatelinkAzureConnectionUpdate PUT /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one {"user_ip_address":"10.0.2.4"}
state: aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address = "10.0.2.4"
  id = "test-project/test-service"
  private_endpoint_id = "${endpoint_id}"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
state: terraform_data.endpoint
  id = <set>
  input.id = <set>
  input.ip = "10.0.2.4"
  output.id = <set>
  output.ip = "10.0.2.4"
```

## 2. Check for drift

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 3. Change the private IP in place

```console
$ terraform apply
```

```diff
 resource "terraform_data" "endpoint" {
   input = {
     id = "${endpoint_id}"
-    ip = "10.0.2.4"
+    ip = "10.0.2.5"
   }
 }

 resource "aiven_azure_privatelink_connection_approval" "test" {
   project             = "test-project"
   service_name        = "test-service"
   private_endpoint_id = terraform_data.endpoint.output.id
   endpoint_ip_address = terraform_data.endpoint.output.ip
 }
```

```diff output
plan: ~ update aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address: "10.0.2.4" -> (known after apply)
  private_endpoint_id: "${endpoint_id}" -> (known after apply)
  state: "active" -> (known after apply)
plan: ~ update terraform_data.endpoint
  input.ip: "10.0.2.4" -> "10.0.2.5"
  output.id: <set> -> (known after apply)
  output.ip: "10.0.2.4" -> (known after apply)
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionUpdate PUT /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one {"user_ip_address":"10.0.2.5"}
state: aiven_azure_privatelink_connection_approval.test
- endpoint_ip_address = "10.0.2.4"
+ endpoint_ip_address = "10.0.2.5"
state: terraform_data.endpoint
- input.ip = "10.0.2.4"
+ input.ip = "10.0.2.5"
- output.ip = "10.0.2.4"
+ output.ip = "10.0.2.5"
```

## 4. Import by project and service

Import has no configuration to copy the ARM ID from, so it uses Aiven's spelling.

```console
$ terraform import aiven_azure_privatelink_connection_approval.test test-project/test-service
```

```diff output
import: aiven_azure_privatelink_connection_approval test-project/test-service
  endpoint_ip_address = "10.0.2.5"
  id = "test-project/test-service"
  private_endpoint_id = "${aiven_endpoint_id}"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 5. Forget the approval without revoking it

```console
$ terraform destroy
```
