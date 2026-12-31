# `aiven_kafka_topic`: a description that can't be removed

A description has at least one character, so an update can't send `""` to clear it. The id in the
title is a row of `internal/protocore/PLAN.md`.

1. [Create a topic with a description](#1-create-a-topic-with-a-description)
2. [R5: remove the description](#2-r5-remove-the-description)
3. [Destroy](#3-destroy)

## 1. Create a topic with a description

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "foo" {
  project           = "${project}"
  service_name      = "${service}"
  topic_name        = "${topic}"
  partitions        = 1
  replication       = 2
  topic_description = "Orders of the shop"
}
```

```diff output
plan: + create aiven_kafka_topic.foo
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":1,"replication":2,"topic_description":"Orders of the shop","topic_name":"${topic}"}
state: aiven_kafka_topic.foo
  id = "${project}/${service}/${topic}"
  partitions = "1"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_description = "Orders of the shop"
  topic_name = "${topic}"
```

## 2. R5: remove the description

The update doesn't send it, and the API keeps it. The next refresh returns it, so the plan removes it
again.

```console
$ terraform apply -expect-changes
```

```diff
 resource "aiven_kafka_topic" "foo" {
-  project           = "${project}"
-  service_name      = "${service}"
-  topic_name        = "${topic}"
-  partitions        = 1
-  replication       = 2
-  topic_description = "Orders of the shop"
+  project      = "${project}"
+  service_name = "${service}"
+  topic_name   = "${topic}"
+  partitions   = 1
+  replication  = 2
 }
```

```diff output
plan: ~ update aiven_kafka_topic.foo
  topic_description: "Orders of the shop" -> null
api: ServiceKafkaTopicUpdate PUT /v1/project/${project}/service/${service}/topic/${topic} {"partitions":1,"replication":2}
state: aiven_kafka_topic.foo
- topic_description = "Orders of the shop"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${topic}
```
