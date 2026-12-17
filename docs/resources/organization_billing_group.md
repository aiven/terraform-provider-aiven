---
page_title: "aiven_organization_billing_group Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an organization billing group.
---

# aiven_organization_billing_group (Resource)

Creates and manages an organization billing group.

## Example Usage

```terraform
resource "aiven_organization_billing_group" "example" {
  organization_id     = data.aiven_organization.example.id            // e.g. "org1a23f456789". Force new
  billing_address_id  = aiven_organization_address.example.address_id // e.g. "addr4b1ff1ceeaa"
  shipping_address_id = aiven_organization_address.example.address_id // e.g. "addr4b1ff1ceeaa"
  billing_contact_emails {
    email = "jane@example.com"
  }
  billing_emails {
    email = "jane@example.com"
  }
  billing_group_name = "Default billing group for the organization"
  payment_method {
    payment_method_id   = "pm4b1ff1ceeaa"
    payment_method_type = "credit_card"
  }

  // OPTIONAL FIELDS
  vat_id              = "FI12345678"
  custom_invoice_text = "Extra billing text"

  /* COMPUTED FIELDS
  billing_group_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  create_time      = "2021-01-01T00:00:00Z"
  */
}

resource "aiven_organization_address" "example" {
  organization_id = data.aiven_organization.example.id // e.g. "org1a23f456789". Force new
  address_lines   = ["Street 1", "Street 2"]
  city            = "Helsinki"
  country_code    = "FI"
  name            = "Aiven Oy"
}

data "aiven_organization" "example" {
  name = "Aiven Ltd"
}
```

## Schema

### Required

- `billing_address_id` (String) Billing address ID. Maximum length: `36`.
- `billing_contact_emails` (Block Set) List of billing contact emails (see [below for nested schema](#nestedblock--billing_contact_emails))
- `billing_emails` (Block Set) List of billing contact emails (see [below for nested schema](#nestedblock--billing_emails))
- `billing_group_name` (String) Billing Group Name. Length must be between `1` and `128`.
- `organization_id` (String) ID of an organization. Maximum length: `36`. Changing this property forces recreation of the resource.
- `payment_method` (Block List, Max: 1) Payment method (see [below for nested schema](#nestedblock--payment_method))
- `shipping_address_id` (String) Shipping address ID. Maximum length: `36`.

### Optional

- `custom_invoice_text` (String) Extra billing text. Maximum length: `256`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `vat_id` (String) VAT ID.

### Read-Only

- `billing_group_id` (String) Billing group ID.
- `create_time` (String) The date when this billing group was created.
- `id` (String) Resource ID composed as: `organization_id/billing_group_id`.

<a id="nestedblock--billing_contact_emails"></a>
### Nested Schema for `billing_contact_emails`

Required:

- `email` (String) Email. Maximum length: `254`.


<a id="nestedblock--billing_emails"></a>
### Nested Schema for `billing_emails`

Required:

- `email` (String) Email. Maximum length: `254`.


<a id="nestedblock--payment_method"></a>
### Nested Schema for `payment_method`

Required:

- `payment_method_id` (String) Payment method ID. Maximum length: `36`.
- `payment_method_type` (String) An enumeration. The possible values are `aws_subscription`, `azure_subscription`, `bank_transfer`, `credit_card`, `custom` and `gcp_subscription`.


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
terraform import aiven_organization_billing_group.example ORGANIZATION_ID/BILLING_GROUP_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_organization_billing_group.example
  identity = {
    organization_id  = "ORGANIZATION_ID"
    billing_group_id = "BILLING_GROUP_ID"
  }
}
```
