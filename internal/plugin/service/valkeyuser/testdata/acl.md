# `aiven_valkey_user`: access control lists

The lists are fields of the API's `access_control` object. A removed list is sent empty, which clears
it, unlike a list of a user config. The ids in the titles are the rows of
`internal/protocore/PLAN.md`.

1. [C1, R13: create with lists](#1-c1-r13-create-with-lists)
2. [R1, R10: change a list](#2-r1-r10-change-a-list)
3. [R2: remove a list](#3-r2-remove-a-list)
4. [R14: set a list to empty](#4-r14-set-a-list-to-empty)
5. [Destroy](#5-destroy)

## 1. C1, R13: create with lists

The API returns `[]` for `valkey_acl_databases`, which isn't set: the state doesn't have it.

```console
$ terraform apply
```

```hcl
resource "aiven_valkey_user" "foo" {
  project      = "${project}"
  service_name = "${service}"
  username     = "${user}"

  valkey_acl_categories = ["+@read"]
  valkey_acl_commands   = ["+set"]
  valkey_acl_keys       = ["session:*"]
  valkey_acl_channels   = ["news*"]
}
```

```diff output
plan: + create aiven_valkey_user.foo
api: ServiceUserCreate POST /v1/project/${project}/service/${service}/user {…}
state: aiven_valkey_user.foo
  id = "${project}/${service}/${user}"
  password = <sensitive>
  project = "${project}"
  service_name = "${service}"
  type = "regular"
  username = "${user}"
  valkey_acl_categories.0 = "+@read"
  valkey_acl_channels.0 = "news*"
  valkey_acl_commands.0 = "+set"
  valkey_acl_keys.0 = "session:*"
```

<details><summary><code>ServiceUserCreate POST /v1/project/${project}/service/${service}/user</code></summary>

```json
{
  "access_control": {
    "valkey_acl_categories": [
      "+@read"
    ],
    "valkey_acl_channels": [
      "news*"
    ],
    "valkey_acl_commands": [
      "+set"
    ],
    "valkey_acl_databases": [],
    "valkey_acl_keys": [
      "session:*"
    ]
  },
  "username": "${user}"
}
```

</details>

## 2. R1, R10: change a list

The update sends the whole `access_control` object.

```console
$ terraform apply
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"

   valkey_acl_categories = ["+@read"]
   valkey_acl_commands   = ["+set"]
   valkey_acl_keys       = ["session:*"]
-  valkey_acl_channels   = ["news*"]
+  valkey_acl_channels   = ["news*", "alerts*"]
 }
```

```diff output
plan: ~ update aiven_valkey_user.foo
  password: <sensitive> -> (known after apply)
  type: "regular" -> (known after apply)
  valkey_acl_channels[1]: null -> "alerts*"
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {…}
state: aiven_valkey_user.foo
+ valkey_acl_channels.1 = "alerts*"
```

<details><summary><code>ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user}</code></summary>

```json
{
  "access_control": {
    "valkey_acl_categories": [
      "+@read"
    ],
    "valkey_acl_channels": [
      "news*",
      "alerts*"
    ],
    "valkey_acl_commands": [
      "+set"
    ],
    "valkey_acl_databases": [],
    "valkey_acl_keys": [
      "session:*"
    ]
  },
  "operation": "set-access-control"
}
```

</details>

## 3. R2: remove a list

The update sends `[]`.

```console
$ terraform apply
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"

   valkey_acl_categories = ["+@read"]
   valkey_acl_commands   = ["+set"]
   valkey_acl_keys       = ["session:*"]
-  valkey_acl_channels   = ["news*", "alerts*"]
 }
```

```diff output
plan: ~ update aiven_valkey_user.foo
  password: <sensitive> -> (known after apply)
  type: "regular" -> (known after apply)
  valkey_acl_channels[0]: "news*" -> null
  valkey_acl_channels[1]: "alerts*" -> null
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {…}
state: aiven_valkey_user.foo
- valkey_acl_channels.0 = "news*"
- valkey_acl_channels.1 = "alerts*"
```

<details><summary><code>ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user}</code></summary>

```json
{
  "access_control": {
    "valkey_acl_categories": [
      "+@read"
    ],
    "valkey_acl_channels": [],
    "valkey_acl_commands": [
      "+set"
    ],
    "valkey_acl_databases": [],
    "valkey_acl_keys": [
      "session:*"
    ]
  },
  "operation": "set-access-control"
}
```

</details>

## 4. R14: set a list to empty

The state has `[]` rather than no value.

```console
$ terraform apply
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"

   valkey_acl_categories = ["+@read"]
   valkey_acl_commands   = ["+set"]
   valkey_acl_keys       = ["session:*"]
+  valkey_acl_channels   = []
 }
```

```diff output
plan: ~ update aiven_valkey_user.foo
  password: <sensitive> -> (known after apply)
  type: "regular" -> (known after apply)
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {…}
```

<details><summary><code>ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user}</code></summary>

```json
{
  "access_control": {
    "valkey_acl_categories": [
      "+@read"
    ],
    "valkey_acl_channels": [],
    "valkey_acl_commands": [
      "+set"
    ],
    "valkey_acl_databases": [],
    "valkey_acl_keys": [
      "session:*"
    ]
  },
  "operation": "set-access-control"
}
```

</details>

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceUserDelete DELETE /v1/project/${project}/service/${service}/user/${user}
```
