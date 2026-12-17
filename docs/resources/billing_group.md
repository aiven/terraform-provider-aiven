---
page_title: "aiven_billing_group Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Reads and deletes existing billing groups https://aiven.io/docs/platform/concepts/billing-groups. This resource is deprecated. Use aiven_organization_billing_group instead. This resource can't be created or updated, and will be removed in the next major release.
---

# aiven_billing_group (Resource)

Reads and deletes existing [billing groups](https://aiven.io/docs/platform/concepts/billing-groups).

~> **This resource is deprecated**
Use `aiven_organization_billing_group` instead. This resource can't be created or updated, and will be removed in the next major release.

## Example Usage

```terraform
resource "aiven_billing_group" "example" {
  parent_id = "foo"
  name      = "foo"

  // OPTIONAL FIELDS
  card_id                 = "foo"
  vat_id                  = "foo"
  address_lines           = ["foo"]
  billing_contact_emails  = ["jane@example.com"]
  billing_currency        = "AUD"
  billing_emails          = ["test@example.com"]
  billing_extra_text      = "foo"
  city                    = "foo"
  company                 = "foo"
  copy_from_billing_group = "foo"
  country_code            = "FI"
  state                   = "foo"
  zip_code                = "foo"

  /* COMPUTED FIELDS
  billing_group_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"
  */
}
```

## Schema

### Required

- `name` (String) Billing group name. Maximum length: `128`.
- `parent_id` (String) Link a billing group to an existing organization by using its ID.

### Optional

- `account_id` (String, Deprecated) Account ID. Maximum length: `36`. **Deprecated**: Use `parent_id` instead. This field will be removed in the next major release.
- `address_lines` (Set of String) Address lines 1 and 2. For example, street, PO box, or building.
- `billing_contact_emails` (Set of String) List of billing groups contact email addresses.
- `billing_currency` (String) Billing currency. The possible values are `AUD`, `CAD`, `CHF`, `DKK`, `EUR`, `GBP`, `JPY`, `NOK`, `NZD`, `SEK`, `SGD` and `USD`.
- `billing_emails` (Set of String) List of project billing email addresses.
- `billing_extra_text` (String) Extra text to be included in all project invoices, e.g. purchase order or cost center number. Maximum length: `1000`.
- `card_id` (String) Credit card ID.
- `city` (String) Address city. Maximum length: `50`.
- `company` (String) Name of a company. Maximum length: `83`.
- `copy_from_billing_group` (String) Billing group ID.
- `country_code` (String) Two letter ISO country code. Maximum length: `2`.
- `state` (String) Address state or province. Maximum length: `30`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))
- `vat_id` (String) EU VAT Identification Number. Maximum length: `64`.
- `zip_code` (String) Address zip code. Maximum length: `36`.

### Read-Only

- `billing_group_id` (String) The [ID of the billing group](https://aiven.io/docs/platform/reference/get-resource-IDs#get-a-billing-group-id). To set up proper dependencies please refer to this variable as a reference.
- `id` (String) Resource ID, equal to `billing_group_id`.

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
terraform import aiven_billing_group.example BILLING_GROUP_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_billing_group.example
  identity = {
    billing_group_id = "BILLING_GROUP_ID"
  }
}
```
