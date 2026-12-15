# `aiven_azure_privatelink_connection_approval`: validation during apply

The IP comes from another resource and is unknown during planning.
Terraform must reject it before sending any request to Aiven.

1. [Reject a non-private IP when it becomes known](#1-reject-a-non-private-ip-when-it-becomes-known)
2. [Destroy](#2-destroy)

## 1. Reject a non-private IP when it becomes known

```console
$ terraform apply
```

```hcl
resource "terraform_data" "endpoint" {
  input = "100.64.0.4"
}

resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = terraform_data.endpoint.output
}
```

```diff output
plan: + create aiven_azure_privatelink_connection_approval.test
plan: + create terraform_data.endpoint
error: must be a private IPv4 address
```

## 2. Destroy

```console
$ terraform destroy
```
