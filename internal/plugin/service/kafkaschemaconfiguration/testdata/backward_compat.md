# `aiven_kafka_schema_configuration`: backward compatibility

State from the last release keeps working, read back by the data source.

1. [Create the configuration with the last release](#1-create-the-configuration-with-the-last-release)
2. [Apply with the current provider](#2-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create the configuration with the last release

```console
$ terraform apply -provider=latest
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "FORWARD"
}

data "aiven_kafka_schema_configuration" "config" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
}
```

```diff output
plan: <= read data.aiven_kafka_schema_configuration.config
plan: + create aiven_kafka_schema_configuration.foo
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "FORWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
state: data.aiven_kafka_schema_configuration.config
  compatibility_level = "FORWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
```

## 2. Apply with the current provider

The current provider reads the old state with no changes.

```console
$ terraform apply
```

```diff output
plan: no changes
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
```
