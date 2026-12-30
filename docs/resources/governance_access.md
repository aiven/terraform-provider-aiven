---
page_title: "aiven_governance_access Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Request access to an Apache Kafka topic in Aiven for Apache Kafka® Governance. Governance https://aiven.io/docs/products/kafka/howto/governance helps you manage your Kafka clusters securely and efficiently through structured policies, roles, and processes. You can manage approval workflows using Terraform and GitHub Actions https://aiven.io/docs/products/kafka/howto/terraform-governance-approvals. Beta resource. This resource is in the beta stage and may change without notice. Set the PROVIDER_AIVEN_ENABLE_BETA environment variable to use the resource.
---

# aiven_governance_access (Resource)

Request access to an Apache Kafka topic in Aiven for Apache Kafka® Governance. [Governance](https://aiven.io/docs/products/kafka/howto/governance) helps you manage your Kafka clusters securely and efficiently through structured policies, roles, and processes.

You can [manage approval workflows using Terraform and GitHub Actions](https://aiven.io/docs/products/kafka/howto/terraform-governance-approvals).

~> **Beta resource**
This resource is in the beta stage and may change without notice. Set the `PROVIDER_AIVEN_ENABLE_BETA` environment variable to use the resource.

## Example Usage

```terraform
resource "aiven_governance_access" "example" {
  organization_id = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  access_data {
    acls {
      operation       = "Write"
      permission_type = "ALLOW"
      resource_name   = "events"
      resource_type   = "Topic"

      // OPTIONAL FIELDS
      host = "*"

      /* COMPUTED FIELDS
      id           = "foo"
      pattern_type = "LITERAL"
      principal    = "foo"
      */
    }
    project_name = "project-1"
    service_name = "service-1"

    // OPTIONAL FIELDS
    username = "api3"
  }
  access_name = "My Access" // Force new
  access_type = "KAFKA"     // Force new

  // OPTIONAL FIELDS
  owner_user_group_id = "ug22ba494e096" // Force new

  /* COMPUTED FIELDS
  access_id = "foo"
  */
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `access_data` (Block List, Max: 1) Access type specific data. Changing this property forces recreation of the resource (see [below for nested schema](#nestedblock--access_data))
- `access_name` (String) Label to describe the access. Changing this property forces recreation of the resource.
- `access_type` (String) An enumeration. The possible value is `KAFKA`. Changing this property forces recreation of the resource.
- `organization_id` (String) ID of an organization. Maximum length: `36`. Changing this property forces recreation of the resource.

### Optional

- `owner_user_group_id` (String) The ID of the group that will own the access. Maximum length: `36`. Changing this property forces recreation of the resource.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `access_id` (String) The ID of the access.
- `id` (String) Resource ID composed as: `organization_id/access_id`.

<a id="nestedblock--access_data"></a>
### Nested Schema for `access_data`

Required:

- `acls` (Block Set) Acls. Changing this property forces recreation of the resource (see [below for nested schema](#nestedblock--access_data--acls))
- `project_name` (String) Project name. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Changing this property forces recreation of the resource.

Optional:

- `username` (String) The service username assigned to the access. Changing this property forces recreation of the resource.

<a id="nestedblock--access_data--acls"></a>
### Nested Schema for `access_data.acls`

Required:

- `operation` (String) An enumeration. The possible values are `Read` and `Write`. Changing this property forces recreation of the resource.
- `permission_type` (String) An enumeration. The possible value is `ALLOW`. Changing this property forces recreation of the resource.
- `resource_name` (String) Acl resource name. Maximum length: `256`. Changing this property forces recreation of the resource.
- `resource_type` (String) An enumeration. The possible value is `Topic`. Changing this property forces recreation of the resource.

Optional:

- `host` (String) The IP address from which a principal is allowed or denied access to the resource. Use `*` for all hosts. Maximum length: `256`. Changing this property forces recreation of the resource.

Read-Only:

- `id` (String) Acl ID.
- `pattern_type` (String) An enumeration. The possible value is `LITERAL`.
- `principal` (String) Acl principal.



<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_governance_access.example ORGANIZATION_ID/ACCESS_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_governance_access.example
  identity = {
    organization_id = "ORGANIZATION_ID"
    access_id       = "ACCESS_ID"
  }
}
```
