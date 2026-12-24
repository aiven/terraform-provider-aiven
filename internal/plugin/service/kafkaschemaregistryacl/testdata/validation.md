# `aiven_kafka_schema_registry_acl`: validation

The plan checks the permission, and accepts wildcard usernames.

1. [Plan an unknown permission](#1-plan-an-unknown-permission)
2. [Plan a wildcard username](#2-plan-a-wildcard-username)
3. [Plan a username with a wildcard suffix](#3-plan-a-username-with-a-wildcard-suffix)

## 1. Plan an unknown permission

```console
$ terraform plan
```

```hcl
resource "aiven_kafka_schema_registry_acl" "foo" {
  project      = "${project}"
  service_name = "${service}"
  resource     = "Subject:topic-1"
  username     = "user-1"
  permission   = "wrong_permission"
}
```

```diff output
error: permission: must be one of "schema_registry_read", "schema_registry_write"
```

## 2. Plan a wildcard username

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema_registry_acl" "foo" {
   project      = "${project}"
   service_name = "${service}"
   resource     = "Subject:topic-1"
-  username     = "user-1"
-  permission   = "wrong_permission"
+  username     = "*"
+  permission   = "schema_registry_read"
 }
```

```diff output
plan: + create aiven_kafka_schema_registry_acl.foo
```

## 3. Plan a username with a wildcard suffix

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema_registry_acl" "foo" {
   project      = "${project}"
   service_name = "${service}"
   resource     = "Subject:topic-1"
-  username     = "*"
+  username     = "group-user-*"
   permission   = "schema_registry_read"
 }
```

```diff output
plan: + create aiven_kafka_schema_registry_acl.foo
```
