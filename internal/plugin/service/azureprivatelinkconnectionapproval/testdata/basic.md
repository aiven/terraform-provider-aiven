# `aiven_azure_privatelink_connection_approval`: approve a connection

Approve the only connection on the service, assign its first IP and check that
the approval stays active after Terraform removes it from state.

1. [Approve the endpoint](#1-approve-the-endpoint)
2. [Check for drift](#2-check-for-drift)
3. [Import by project and service](#3-import-by-project-and-service)
4. [Forget the approval without revoking it](#4-forget-the-approval-without-revoking-it)

## 1. Approve the endpoint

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
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionApproval POST /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one/approve
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
api: ServicePrivatelinkAzureConnectionUpdate PUT /v1/project/test-project/service/test-service/privatelink/azure/connections/plc-one {"user_ip_address":"10.0.2.4"}
api: ServicePrivatelinkAzureRefresh POST /v1/project/test-project/service/test-service/privatelink/azure/refresh
state: aiven_azure_privatelink_connection_approval.test
  endpoint_ip_address = "10.0.2.4"
  id = "test-project/test-service"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 2. Check for drift

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 3. Import by project and service

```console
$ terraform import aiven_azure_privatelink_connection_approval.test test-project/test-service
```

```diff output
import: aiven_azure_privatelink_connection_approval test-project/test-service
  endpoint_ip_address = "10.0.2.4"
  id = "test-project/test-service"
  privatelink_connection_id = "plc-one"
  project = "test-project"
  service_name = "test-service"
  state = "active"
```

## 4. Forget the approval without revoking it

```console
$ terraform destroy
```
