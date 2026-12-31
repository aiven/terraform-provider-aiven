# `aiven_kafka_schema_configuration`: a level removed from the config

`compatibility_level` is computed: without it in the config, the state follows the API. The ids in
the titles are the rows of `internal/protocore/PLAN.md`.

1. [Set the level](#1-set-the-level)
2. [R4: remove the level](#2-r4-remove-the-level)
3. [Apply without the level](#3-apply-without-the-level)
4. [Change the level behind Terraform's back](#4-change-the-level-behind-terraforms-back)
5. [R11: plan with the new level](#5-r11-plan-with-the-new-level)
6. [Destroy](#6-destroy)

## 1. Set the level

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "FORWARD"
}
```

```diff output
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"FORWARD"}
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "FORWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
```

## 2. R4: remove the level

The API keeps it.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
-  project             = "${project}"
-  service_name        = "${service}"
-  compatibility_level = "FORWARD"
+  project      = "${project}"
+  service_name = "${service}"
 }
```

```diff output
plan: no changes
```

## 3. Apply without the level

There is nothing to change.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
-  project             = "${project}"
-  service_name        = "${service}"
-  compatibility_level = "FORWARD"
+  project      = "${project}"
+  service_name = "${service}"
 }
```

```diff output
plan: no changes
```

## 4. Change the level behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility": "FULL"}
```

## 5. R11: plan with the new level

The level isn't configured, so the state takes it.

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 6. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
```
