# `aiven_valkey_user`: write-only password

A write-only password is in no plan and no state, so only a new `password_wo_version` sends it. The
ids in the titles are the rows of `internal/protocore/PLAN.md`.

1. [R9: create with a write-only password](#1-r9-create-with-a-write-only-password)
2. [R9: a new password without a new version is ignored](#2-r9-a-new-password-without-a-new-version-is-ignored)
3. [R9: change the password and its version](#3-r9-change-the-password-and-its-version)
4. [R9: remove the password and its version](#4-r9-remove-the-password-and-its-version)
5. [Destroy](#5-destroy)

## 1. R9: create with a write-only password

```console
$ terraform apply
```

```hcl
resource "aiven_valkey_user" "foo" {
  project      = "${project}"
  service_name = "${service}"
  username     = "${user}"

  password_wo         = "first-password"
  password_wo_version = 1
}
```

```diff output
plan: + create aiven_valkey_user.foo
api: ServiceUserCreate POST /v1/project/${project}/service/${service}/user {…}
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {"new_password":"<sensitive>","operation":"reset-credentials"}
state: aiven_valkey_user.foo
  id = "${project}/${service}/${user}"
  password_wo_version = "1"
  project = "${project}"
  service_name = "${service}"
  type = "regular"
  username = "${user}"
```

<details><summary><code>ServiceUserCreate POST /v1/project/${project}/service/${service}/user</code></summary>

```json
{
  "access_control": {
    "valkey_acl_categories": [],
    "valkey_acl_channels": [],
    "valkey_acl_commands": [],
    "valkey_acl_databases": [],
    "valkey_acl_keys": []
  },
  "username": "${user}"
}
```

</details>

## 2. R9: a new password without a new version is ignored

Terraform stores no write-only value, so it can't see the change. The API keeps the first password
until the version changes.

```console
$ terraform plan
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"

-  password_wo         = "first-password"
+  password_wo         = "second-password"
   password_wo_version = 1
 }
```

```diff output
plan: no changes
```

## 3. R9: change the password and its version

```console
$ terraform apply
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"

-  password_wo         = "first-password"
-  password_wo_version = 1
+  password_wo         = "second-password"
+  password_wo_version = 2
 }
```

```diff output
plan: ~ update aiven_valkey_user.foo
  password_wo_version: 1 -> 2
  type: "regular" -> (known after apply)
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {"new_password":"<sensitive>","operation":"reset-credentials"}
state: aiven_valkey_user.foo
- password_wo_version = "1"
+ password_wo_version = "2"
```

## 4. R9: remove the password and its version

The removed version triggers a reset without a password: the API generates one, which the state
gets.

```console
$ terraform apply
```

```diff
 resource "aiven_valkey_user" "foo" {
   project      = "${project}"
   service_name = "${service}"
   username     = "${user}"
-
-  password_wo         = "second-password"
-  password_wo_version = 2
 }
```

```diff output
plan: ~ update aiven_valkey_user.foo
  password_wo_version: 2 -> null
  type: "regular" -> (known after apply)
api: ServiceUserCredentialsModify PUT /v1/project/${project}/service/${service}/user/${user} {"operation":"reset-credentials"}
state: aiven_valkey_user.foo
+ password = <sensitive>
- password_wo_version = "2"
```

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceUserDelete DELETE /v1/project/${project}/service/${service}/user/${user}
```
