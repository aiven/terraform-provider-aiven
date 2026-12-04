---
page_title: "aiven_billing_group Data Source - terraform-provider-aiven"
subcategory: ""
description: |-
  Gets information about a billing group. This data source is deprecated. Use aiven_organization_billing_group instead. This data source will be removed in the next major release.
---

# aiven_billing_group (Data Source)

Gets information about a billing group.

~> **This data source is deprecated**
Use `aiven_organization_billing_group` instead. This data source will be removed in the next major release.

## Example Usage

```terraform
data "aiven_billing_group" "example" {
  billing_group_id = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"

  /* COMPUTED FIELDS
  card_id                 = "foo"
  parent_id               = "foo"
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
  name                    = "foo"
  state                   = "foo"
  zip_code                = "foo"
  */
}
```

## Schema

### Required

- `billing_group_id` (String) The [ID of the billing group](https://aiven.io/docs/platform/reference/get-resource-IDs#get-a-billing-group-id). To set up proper dependencies please refer to this variable as a reference.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `account_id` (String, Deprecated) Account ID. **Deprecated**: Use `parent_id` instead. This field will be removed in the next major release.
- `address_lines` (Set of String) Address lines 1 and 2. For example, street, PO box, or building.
- `billing_contact_emails` (Set of String) List of billing groups contact email addresses.
- `billing_currency` (String) Billing currency. The possible values are `AUD`, `CAD`, `CHF`, `DKK`, `EUR`, `GBP`, `JPY`, `NOK`, `NZD`, `SEK`, `SGD` and `USD`.
- `billing_emails` (Set of String) List of project billing email addresses.
- `billing_extra_text` (String) Extra text to be included in all project invoices, e.g. purchase order or cost center number.
- `card_id` (String) Credit card ID.
- `city` (String) Address city.
- `company` (String) Name of a company.
- `copy_from_billing_group` (String) Billing group ID.
- `country_code` (String) Two letter ISO country code.
- `id` (String) Resource ID, equal to `billing_group_id`.
- `name` (String) Billing group name.
- `parent_id` (String) Link a billing group to an existing organization by using its ID.
- `state` (String) Address state or province.
- `vat_id` (String) EU VAT Identification Number.
- `zip_code` (String) Address zip code.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
