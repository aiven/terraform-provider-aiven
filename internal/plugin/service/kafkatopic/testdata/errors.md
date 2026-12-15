# `aiven_kafka_topic`: errors

Errors for a topic that doesn't exist, and for one that already does.

1. [Import a missing topic](#1-import-a-missing-topic)
2. [Read a missing topic](#2-read-a-missing-topic)
3. [Create a topic twice](#3-create-a-topic-twice)
4. [Destroy](#4-destroy)

## 1. Import a missing topic

Importing a missing topic fails.

```console
$ terraform import aiven_kafka_topic.topic ${project}/${service}/${missing}
```

```hcl
resource "aiven_kafka_topic" "topic" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${missing}"
  partitions   = 5
  replication  = 2
}
```

```diff output
error: Cannot import non-existent remote object
```

## 2. Read a missing topic

Unlike the resource, which drops a missing topic from the state, the data source fails.

```console
$ terraform plan
```

```hcl
data "aiven_kafka_topic" "missing" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${missing}"
}
```

```diff output
error: Topic not found
```

## 3. Create a topic twice

A second topic with the same name conflicts with the first.

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "topic" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${topic}"
  partitions   = 5
  replication  = 2
}

resource "aiven_kafka_topic" "topic_conflict" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${topic}"
  partitions   = 5
  replication  = 2

  depends_on = [aiven_kafka_topic.topic]
}
```

```diff output
plan: + create aiven_kafka_topic.topic
plan: + create aiven_kafka_topic.topic_conflict
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":5,"replication":2,"topic_name":"${topic}"}
error: topic conflict, already exists: "${topic}"
```

## 4. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${topic}
```
