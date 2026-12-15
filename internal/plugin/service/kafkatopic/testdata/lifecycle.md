# `aiven_kafka_topic`: lifecycle

A topic's partitions grow in place, can't shrink, and a new name replaces the topic.

1. [Create a topic](#1-create-a-topic)
2. [Increase the partitions](#2-increase-the-partitions)
3. [Decrease the partitions](#3-decrease-the-partitions)
4. [Rename the topic](#4-rename-the-topic)
5. [Destroy](#5-destroy)

## 1. Create a topic

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "orders" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${orders}"
  partitions   = 3
  replication  = 2

  config {
    cleanup_policy = "delete"
    retention_ms   = "86400000"
  }
}
```

```diff output
plan: + create aiven_kafka_topic.orders
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {…}
state: aiven_kafka_topic.orders
  config.0.cleanup_policy = "delete"
  config.0.retention_ms = "86400000"
  id = "${project}/${service}/${orders}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_name = "${orders}"
```

<details><summary><code>ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic</code></summary>

```json
{
  "config": {
    "cleanup_policy": "delete",
    "retention_ms": 86400000
  },
  "partitions": 3,
  "replication": 2,
  "topic_name": "${orders}"
}
```

</details>

## 2. Increase the partitions

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "orders" {
   project      = "${project}"
   service_name = "${service}"
   topic_name   = "${orders}"
-  partitions   = 3
+  partitions   = 4
   replication  = 2

   config {
     cleanup_policy = "delete"
     retention_ms   = "86400000"
   }
 }
```

```diff output
plan: ~ update aiven_kafka_topic.orders
  partitions: 3 -> 4
api: ServiceKafkaTopicUpdate PUT /v1/project/${project}/service/${service}/topic/${orders} {"config":{"cleanup_policy":"delete","retention_ms":86400000},"partitions":4,"replication":2}
state: aiven_kafka_topic.orders
- partitions = "3"
+ partitions = "4"
```

## 3. Decrease the partitions

The plan refuses to decrease them, before any write.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "orders" {
   project      = "${project}"
   service_name = "${service}"
   topic_name   = "${orders}"
-  partitions   = 4
+  partitions   = 2
   replication  = 2

   config {
     cleanup_policy = "delete"
     retention_ms   = "86400000"
   }
 }
```

```diff output
error: number of partitions cannot be decreased
```

## 4. Rename the topic

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "orders" {
   project      = "${project}"
   service_name = "${service}"
-  topic_name   = "${orders}"
+  topic_name   = "${orders_v2}"
   partitions   = 4
   replication  = 2

   config {
     cleanup_policy = "delete"
     retention_ms   = "86400000"
   }
 }
```

```diff output
plan: -/+ replace aiven_kafka_topic.orders
  id: "${project}/${service}/${orders}" -> (known after apply)
  topic_name: "${orders}" -> "${orders_v2}" (forces replacement)
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {…}
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${orders}
state: aiven_kafka_topic.orders
- id = "${project}/${service}/${orders}"
+ id = "${project}/${service}/${orders_v2}"
- topic_name = "${orders}"
+ topic_name = "${orders_v2}"
```

<details><summary><code>ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic</code></summary>

```json
{
  "config": {
    "cleanup_policy": "delete",
    "retention_ms": 86400000
  },
  "partitions": 4,
  "replication": 2,
  "topic_name": "${orders_v2}"
}
```

</details>

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${orders_v2}
```
