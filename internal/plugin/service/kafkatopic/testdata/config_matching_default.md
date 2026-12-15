# `aiven_kafka_topic`: config matching default

A config value equal to the Kafka default (7 days) stays in the state, with no drift. The API
reports such a value as a default, so the provider keeps it only when the state says the user set
it.

1. [Create a topic with a default value](#1-create-a-topic-with-a-default-value)
2. [Import it](#2-import-it)
3. [Destroy](#3-destroy)

## 1. Create a topic with a default value

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "foo" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${foo}"
  partitions   = 3
  replication  = 2

  config {
    retention_ms = "604800000"
  }
}
```

```diff output
plan: + create aiven_kafka_topic.foo
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"config":{"retention_ms":604800000},"partitions":3,"replication":2,"topic_name":"${foo}"}
state: aiven_kafka_topic.foo
  config.0.retention_ms = "604800000"
  id = "${project}/${service}/${foo}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_name = "${foo}"
```

## 2. Import it

Known limitation: an import has no prior state, so it drops the default-matching value.

```console
$ terraform import aiven_kafka_topic.foo ${project}/${service}/${foo}
```

```diff output
import: aiven_kafka_topic ${project}/${service}/${foo}
  id = "${project}/${service}/${foo}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  topic_name = "${foo}"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${foo}
```
