# `aiven_organization_address`: optional strings

A removed string is sent as `""`, which clears it. The ids in the titles are the rows of
`internal/protocore/PLAN.md`.

1. [Create with every field](#1-create-with-every-field)
2. [R1: change a string](#2-r1-change-a-string)
3. [R2, R12: remove the strings](#3-r2-r12-remove-the-strings)
4. [Destroy](#4-destroy)

## 1. Create with every field

```console
$ terraform apply
```

```hcl
data "aiven_organization" "foo" {
  name = "${organization}"
}

resource "aiven_organization_address" "foo" {
  organization_id = data.aiven_organization.foo.id
  name            = "Test Company"
  address_lines   = ["123 Main St", "Suite 456"]
  city            = "Berlin"
  country_code    = "DE"
  state           = "Berlin"
  zip_code        = "10115"
}
```

```diff output
plan: + create aiven_organization_address.foo
api: OrganizationAddressCreate POST /v1/organization/<masked-2>/addresses {…}
state: aiven_organization_address.foo
  address_id = <masked-1>
  address_lines.0 = "123 Main St"
  address_lines.1 = "Suite 456"
  city = "Berlin"
  country_code = "DE"
  create_time = <set>
  id = "<masked-2>/<masked-1>"
  name = "Test Company"
  organization_id = <masked-2>
  state = "Berlin"
  update_time = <set>
  zip_code = "10115"
state: data.aiven_organization.foo
```

<details><summary><code>OrganizationAddressCreate POST /v1/organization/&lt;masked-2&gt;/addresses</code></summary>

```json
{
  "address_lines": [
    "123 Main St",
    "Suite 456"
  ],
  "city": "Berlin",
  "country_code": "DE",
  "name": "Test Company",
  "state": "Berlin",
  "zip_code": "10115"
}
```

</details>

## 2. R1: change a string

```console
$ terraform apply
```

```diff
 data "aiven_organization" "foo" {
   name = "${organization}"
 }

 resource "aiven_organization_address" "foo" {
   organization_id = data.aiven_organization.foo.id
   name            = "Test Company"
   address_lines   = ["123 Main St", "Suite 456"]
   city            = "Berlin"
   country_code    = "DE"
   state           = "Berlin"
-  zip_code        = "10115"
+  zip_code        = "10117"
 }
```

```diff output
plan: ~ update aiven_organization_address.foo
  update_time: <set> -> (known after apply)
  zip_code: "10115" -> "10117"
api: OrganizationAddressUpdate PATCH /v1/organization/<masked-2>/address/<masked-1> {…}
state: aiven_organization_address.foo
- zip_code = "10115"
+ zip_code = "10117"
```

<details><summary><code>OrganizationAddressUpdate PATCH /v1/organization/&lt;masked-2&gt;/address/&lt;masked-1&gt;</code></summary>

```json
{
  "address_lines": [
    "123 Main St",
    "Suite 456"
  ],
  "city": "Berlin",
  "country_code": "DE",
  "name": "Test Company",
  "state": "Berlin",
  "zip_code": "10117"
}
```

</details>

## 3. R2, R12: remove the strings

The update sends `""`. The state has no value for the empty strings the API returns.

```console
$ terraform apply
```

```diff
 data "aiven_organization" "foo" {
   name = "${organization}"
 }

 resource "aiven_organization_address" "foo" {
   organization_id = data.aiven_organization.foo.id
   name            = "Test Company"
   address_lines   = ["123 Main St", "Suite 456"]
   city            = "Berlin"
   country_code    = "DE"
-  state           = "Berlin"
-  zip_code        = "10117"
 }
```

```diff output
plan: ~ update aiven_organization_address.foo
  state: "Berlin" -> null
  update_time: <set> -> (known after apply)
  zip_code: "10117" -> null
api: OrganizationAddressUpdate PATCH /v1/organization/<masked-2>/address/<masked-1> {…}
state: aiven_organization_address.foo
- state = "Berlin"
- zip_code = "10117"
```

<details><summary><code>OrganizationAddressUpdate PATCH /v1/organization/&lt;masked-2&gt;/address/&lt;masked-1&gt;</code></summary>

```json
{
  "address_lines": [
    "123 Main St",
    "Suite 456"
  ],
  "city": "Berlin",
  "country_code": "DE",
  "name": "Test Company",
  "state": "",
  "zip_code": ""
}
```

</details>

## 4. Destroy

```console
$ terraform destroy
```

```diff output
api: OrganizationAddressDelete DELETE /v1/organization/<masked-2>/address/<masked-1>
```
