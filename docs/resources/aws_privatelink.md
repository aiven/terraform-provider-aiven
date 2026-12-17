---
page_title: "aiven_aws_privatelink Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an AWS PrivateLink for Aiven services https://aiven.io/docs/platform/howto/use-aws-privatelinks in a VPC. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_aws_privatelink (Resource)

Creates and manages an [AWS PrivateLink for Aiven services](https://aiven.io/docs/platform/howto/use-aws-privatelinks) in a VPC. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_aws_privatelink" "example" {
  project      = "my-project" // Force new
  service_name = "foo" // Force new
  principals   = ["arn:aws:iam::012345678901:root"]

  // OPTIONAL FIELDS
  supported_regions = ["eu-west-1"]

  /* COMPUTED FIELDS
  aws_service_id   = "foo"
  aws_service_name = "my-aws-service-name"
  state            = "active"
  */
}
```

## Schema

### Required

- `principals` (Set of String) ARNs of principals allowed connecting to the service.
- `project` (String) Project name. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Changing this property forces recreation of the resource.

### Optional

- `supported_regions` (Set of String) Allow new connections to the endpoint from these regions, in addition to the region the endpoint is in.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `aws_service_id` (String) AWS VPC endpoint service ID.
- `aws_service_name` (String) AWS VPC endpoint service name.
- `id` (String) Resource ID composed as: `project/service_name`.
- `state` (String) Privatelink resource state. The possible values are `active`, `creating` and `deleting`.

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
terraform import aiven_aws_privatelink.example PROJECT/SERVICE_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_aws_privatelink.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
  }
}
```
