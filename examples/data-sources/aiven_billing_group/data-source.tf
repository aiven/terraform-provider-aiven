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
