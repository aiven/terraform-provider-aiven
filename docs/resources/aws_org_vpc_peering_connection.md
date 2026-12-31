---
page_title: "aiven_aws_org_vpc_peering_connection Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an AWS VPC peering connection with an Aiven Organization VPC. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_aws_org_vpc_peering_connection (Resource)

Creates and manages an AWS VPC peering connection with an Aiven Organization VPC. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_aws_org_vpc_peering_connection" "example" {
  organization_id     = data.aiven_organization.example.id                 // e.g. "org1a23f456789". Force new
  organization_vpc_id = aiven_organization_vpc.example.organization_vpc_id // e.g. "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d". Force new
  aws_account_id      = "123456789012"                                     // Force new
  aws_vpc_id          = "vpc-2f09a348"                                     // Force new
  aws_vpc_region      = "us-east-1"                                        // Force new

  /* COMPUTED FIELDS
  aws_vpc_peering_connection_id = "pcx-1234567890abcdef0"
  peering_connection_id         = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  state                         = "ACTIVE"
  */
}

resource "aiven_organization_vpc" "example" {
  organization_id       = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  cloud_name            = "aws-eu-west-1"                    // Force new
  network_cidr          = "10.0.0.0/24"                      // Force new
  organization_vpc_name = "My organization VPC"
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `aws_account_id` (String) AWS account ID. Maximum length: `1024`. Changing this property forces recreation of the resource.
- `aws_vpc_id` (String) AWS VPC ID. Maximum length: `1024`. Changing this property forces recreation of the resource.
- `aws_vpc_region` (String) The AWS region of the peered VPC. For example, `eu-central-1`. Maximum length: `1024`. Changing this property forces recreation of the resource.
- `organization_id` (String) ID of an organization. Changing this property forces recreation of the resource.
- `organization_vpc_id` (String) Organization VPC ID. Must be a valid UUID. Changing this property forces recreation of the resource.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `aws_vpc_peering_connection_id` (String) The ID of the AWS VPC peering connection.
- `id` (String) Resource ID composed as: `organization_id/organization_vpc_id/aws_account_id/aws_vpc_id/aws_vpc_region`.
- `peering_connection_id` (String) Organization peering connection ID.
- `state` (String) State of the peering connection. The possible values are `ACTIVE`, `APPROVED`, `APPROVED_PEER_REQUESTED`, `DELETED`, `DELETED_BY_PEER`, `DELETING`, `ERROR`, `INVALID_SPECIFICATION`, `PENDING_PEER` and `REJECTED_BY_PEER`.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `default` (String, Deprecated) Timeout for all operations. Deprecated, use operation-specific timeouts instead.
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_aws_org_vpc_peering_connection.example ORGANIZATION_ID/ORGANIZATION_VPC_ID/AWS_ACCOUNT_ID/AWS_VPC_ID/AWS_VPC_REGION
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_aws_org_vpc_peering_connection.example
  identity = {
    organization_id     = "ORGANIZATION_ID"
    organization_vpc_id = "ORGANIZATION_VPC_ID"
    aws_account_id      = "AWS_ACCOUNT_ID"
    aws_vpc_id          = "AWS_VPC_ID"
    aws_vpc_region      = "AWS_VPC_REGION"
  }
}
```
