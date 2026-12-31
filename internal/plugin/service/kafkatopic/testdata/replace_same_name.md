# `aiven_kafka_topic`: replace under the same name

A name known only after apply skips the plan's check that the topic doesn't exist yet. Replacing
the topic under the same name deletes the old topic, then creates the new one while Kafka may still
be deleting the old one. The new topic exists after the apply.

1. [Create a topic with a computed name](#1-create-a-topic-with-a-computed-name)
2. [Replace it under the same name](#2-replace-it-under-the-same-name)
3. [Plan again](#3-plan-again)
4. [Destroy](#4-destroy)

## 1. Create a topic with a computed name

```console
$ terraform apply -summary
```

```hcl
resource "aiven_kafka_topic" "orders" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = terraform_data.name.output
  partitions   = 3
  replication  = 2
}

resource "terraform_data" "name" {
  input            = "${orders}"
  triggers_replace = "1"
}
```

```diff output
plan: 2 to create
api: ServiceKafkaTopicCreate (1 calls)
state: 2 resources
```

## 2. Replace it under the same name

The replaced `terraform_data` makes the name unknown until apply, so the topic is replaced.

```console
$ terraform apply -summary
```

```diff
 resource "aiven_kafka_topic" "orders" {
   project      = "${project}"
   service_name = "${service}"
   topic_name   = terraform_data.name.output
   partitions   = 3
   replication  = 2
 }

 resource "terraform_data" "name" {
   input            = "${orders}"
-  triggers_replace = "1"
+  triggers_replace = "2"
 }
```

```diff output
plan: 2 to replace
api: ServiceKafkaTopicCreate (1 calls)
api: ServiceKafkaTopicDelete (1 calls)
state: 2 resources
```

## 3. Plan again

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 4. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${orders}
```
