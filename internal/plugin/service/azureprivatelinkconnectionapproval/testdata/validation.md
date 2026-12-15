# `aiven_azure_privatelink_connection_approval`: validation during planning

Invalid addresses and endpoint IDs must fail before Terraform calls Aiven.

1. [Reject IPv6 during planning](#1-reject-ipv6-during-planning)
2. [Reject an empty IP during planning](#2-reject-an-empty-ip-during-planning)
3. [Reject an IPv4 address outside the private ranges before approval](#3-reject-an-ipv4-address-outside-the-private-ranges-before-approval)
4. [Reject a connection ID in place of an Azure resource ID](#4-reject-a-connection-id-in-place-of-an-azure-resource-id)

## 1. Reject IPv6 during planning

```console
$ terraform plan
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = "::1"
}
```

```diff output
error: must be a valid IPv4 address
```

## 2. Reject an empty IP during planning

```console
$ terraform plan
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = ""
}
```

```diff output
error: must be a valid IPv4 address
```

## 3. Reject an IPv4 address outside the private ranges before approval

```console
$ terraform plan
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  endpoint_ip_address = "100.64.0.4"
}
```

```diff output
error: must be a private IPv4 address
```

## 4. Reject a connection ID in place of an Azure resource ID

```console
$ terraform plan
```

```hcl
resource "aiven_azure_privatelink_connection_approval" "test" {
  project             = "test-project"
  service_name        = "test-service"
  private_endpoint_id = "plc-one"
  endpoint_ip_address = "10.0.2.4"
}
```

```diff output
error: must match pattern
```
