# `aiven_kafka_topic`: termination protection

A protected topic can't be deleted: the plan fails. Turning the protection off is an update whose
API write leaves the protection out, as it lives in Terraform only.

1. [Create a protected topic](#1-create-a-protected-topic)
2. [Delete the topic](#2-delete-the-topic)
3. [Turn the protection off](#3-turn-the-protection-off)
4. [Destroy](#4-destroy)

## 1. Create a protected topic

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "foo" {
  project                = "${project}"
  service_name           = "${service}"
  topic_name             = "${foo}"
  partitions             = 3
  replication            = 2
  termination_protection = true
}
```

```diff output
plan: + create aiven_kafka_topic.foo
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":3,"replication":2,"topic_name":"${foo}"}
state: aiven_kafka_topic.foo
  id = "${project}/${service}/${foo}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "true"
  topic_name = "${foo}"
```

## 2. Delete the topic

```console
$ terraform apply
```

```diff
-resource "aiven_kafka_topic" "foo" {
-  project                = "${project}"
-  service_name           = "${service}"
-  topic_name             = "${foo}"
-  partitions             = 3
-  replication            = 2
-  termination_protection = true
-}
+# The topic is gone from the config.
```

```diff output
error: has termination protection enabled and cannot be deleted
```

## 3. Turn the protection off

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "foo" {
   project                = "${project}"
   service_name           = "${service}"
   topic_name             = "${foo}"
   partitions             = 3
   replication            = 2
-  termination_protection = true
+  termination_protection = false
 }
```

```diff output
plan: ~ update aiven_kafka_topic.foo
  termination_protection: true -> false
api: ServiceKafkaTopicUpdate PUT /v1/project/${project}/service/${service}/topic/${foo} {"partitions":3,"replication":2}
state: aiven_kafka_topic.foo
- termination_protection = "true"
+ termination_protection = "false"
```

## 4. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${foo}
```
