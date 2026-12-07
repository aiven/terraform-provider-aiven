# `aiven_kafka_schema_configuration`: basic

The registry's global compatibility level: set, changed, reset on delete, and restored after a
change outside Terraform.

Record the outputs with:

```sh
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkaschemaconfiguration task test-acc -- -run TestAccAivenKafkaSchemaConfiguration
```

1. [Set the level](#1-set-the-level)
2. [Change the level](#2-change-the-level)
3. [Delete the configuration](#3-delete-the-configuration)
4. [Create it without a level](#4-create-it-without-a-level)
5. [Set the level behind Terraform's back](#5-set-the-level-behind-terraforms-back)
6. [Restore the level](#6-restore-the-level)
7. [Destroy](#7-destroy)

## 1. Set the level

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "BACKWARD"
}
```

```diff output
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
```

## 2. Change the level

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
-  compatibility_level = "BACKWARD"
+  compatibility_level = "FORWARD"
 }
```

```diff output
plan: ~ update aiven_kafka_schema_configuration.foo
  compatibility_level: "BACKWARD" -> "FORWARD"
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"FORWARD"}
state: aiven_kafka_schema_configuration.foo
- compatibility_level = "BACKWARD"
+ compatibility_level = "FORWARD"
```

## 3. Delete the configuration

A delete resets the level to the registry default, BACKWARD.

```console
$ terraform apply
```

```diff
-resource "aiven_kafka_schema_configuration" "foo" {
-  project             = "${project}"
-  service_name        = "${service}"
-  compatibility_level = "FORWARD"
-}
+# The configuration is gone from the config.
```

```diff output
plan: - delete aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
state: - aiven_kafka_schema_configuration.foo
```

## 4. Create it without a level

A create without a level keeps the registry's.

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project      = "${project}"
  service_name = "${service}"
}
```

```diff output
plan: + create aiven_kafka_schema_configuration.foo
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
```

## 5. Set the level behind Terraform's back

A level set outside Terraform shows in the refresh, and the apply restores the configured one.

```console
$ api PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility": "FULL"}
```

## 6. Restore the level

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project      = "${project}"
   service_name = "${service}"
+  compatibility_level = "BACKWARD"
 }
```

```diff output
plan: ~ update aiven_kafka_schema_configuration.foo
  compatibility_level: "FULL" -> "BACKWARD"
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
```

## 7. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
```
