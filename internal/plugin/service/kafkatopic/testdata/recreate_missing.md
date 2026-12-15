# `aiven_kafka_topic`: recreate missing

Kafka loses its topics on a power cycle without backups. A refresh finds the topic missing, and the
next apply creates it again, with no manual state cleanup.

1. [Create a topic](#1-create-a-topic)
2. [Delete it behind Terraform's back](#2-delete-it-behind-terraforms-back)
3. [Plan the missing topic](#3-plan-the-missing-topic)
4. [Create it again](#4-create-it-again)
5. [Destroy](#5-destroy)

## 1. Create a topic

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
```

```diff output
plan: + create aiven_kafka_topic.topic
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":5,"replication":2,"topic_name":"${topic}"}
state: aiven_kafka_topic.topic
  id = "${project}/${service}/${topic}"
  partitions = "5"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_name = "${topic}"
```

## 2. Delete it behind Terraform's back

```console
$ api DELETE /v1/project/${project}/service/${service}/topic/${topic}
```

## 3. Plan the missing topic

```console
$ terraform plan
```

```diff output
plan: + create aiven_kafka_topic.topic
```

## 4. Create it again

```console
$ terraform apply
```

```diff output
plan: + create aiven_kafka_topic.topic
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":5,"replication":2,"topic_name":"${topic}"}
```

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${topic}
```
