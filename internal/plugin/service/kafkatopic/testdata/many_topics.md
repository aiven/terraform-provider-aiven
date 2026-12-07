# `aiven_kafka_topic`: many topics

Terraform creates hundreds of topics without hitting API limits.

1. [Create 451 topics](#1-create-451-topics)
2. [Destroy](#2-destroy)

## 1. Create 451 topics

```console
$ terraform apply -summary
```

```hcl
resource "aiven_kafka_topic" "foo" {
  count = 451

  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${foo}-${count.index}"
  partitions   = 3
  replication  = 2
}
```

```diff output
plan: 451 to create
api: ServiceKafkaTopicCreate (451 calls)
state: 451 resources
```

## 2. Destroy

```console
$ terraform destroy -summary
```

```diff output
api: ServiceKafkaTopicDelete (451 calls)
```
