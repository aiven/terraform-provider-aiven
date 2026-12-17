---
page_title: "aiven_opensearch_security_plugin_config Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Enables and manages OpenSearch Security for an Aiven for OpenSearch® service https://aiven.io/docs/products/opensearch/concepts/os-security. After enabling OpenSearch Security management, manage user authentication and access control with the OpenSearch Security Dashboard or OpenSearch Security API. Once enabled, OpenSearch Security management cannot be disabled. To disable it, contact Aiven support https://aiven.io/support-services. Once it's enabled, you can no longer use Aiven Terraform Provider to manage access controls for that service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_opensearch_security_plugin_config (Resource)

Enables and manages [OpenSearch Security for an Aiven for OpenSearch® service](https://aiven.io/docs/products/opensearch/concepts/os-security).

After enabling OpenSearch Security management, manage user authentication and access control with the OpenSearch Security Dashboard or OpenSearch Security API.

**Once enabled, OpenSearch Security management cannot be disabled.** To disable it, [contact Aiven support](https://aiven.io/support-services).

Once it's enabled, **you can no longer use Aiven Terraform Provider to manage access controls for that service**. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_opensearch_security_plugin_config" "example" {
  project        = aiven_opensearch.example_opensearch.project      // e.g. "my-project". Force new
  service_name   = aiven_opensearch.example_opensearch.service_name // e.g. "my-opensearch". Force new
  admin_password = "h3.2aD!z2"

  /* COMPUTED FIELDS
  admin_enabled = true
  available     = true
  enabled       = true
  */
}

resource "aiven_opensearch" "example_opensearch" {
  project      = "my-project"
  plan         = "startup-4"
  service_name = "example-opensearch"
}
```

## Schema

### Required

- `admin_password` (String, Sensitive) Current os-sec-admin password. Length must be between `8` and `256`.
- `project` (String) Project name. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Changing this property forces recreation of the resource.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `admin_enabled` (Boolean) Security plugin admin defined.
- `available` (Boolean) Opensearch security available for the service.
- `enabled` (Boolean) Opensearch security enabled for the service.
- `id` (String) Resource ID composed as: `project/service_name`.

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
terraform import aiven_opensearch_security_plugin_config.example PROJECT/SERVICE_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_opensearch_security_plugin_config.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
  }
}
```
