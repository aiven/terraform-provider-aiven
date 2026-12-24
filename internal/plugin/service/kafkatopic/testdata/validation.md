# `aiven_kafka_topic`: validation

Config checks that fail the plan, before any API call.

1. [Plan two config blocks](#1-plan-two-config-blocks)
2. [Plan a local retention over the retention](#2-plan-a-local-retention-over-the-retention)
3. [Plan an infinite retention](#3-plan-an-infinite-retention)
4. [Plan a local retention without a retention](#4-plan-a-local-retention-without-a-retention)

## 1. Plan two config blocks

```console
$ terraform plan
```

```hcl
resource "aiven_kafka_topic" "topic" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${topic}"
  partitions   = 5
  replication  = 2

  config {
    retention_ms = 1000
  }

  config {
    segment_ms = 2000
  }
}
```

```diff output
error: config: item count must be at most 1
```

## 2. Plan a local retention over the retention

```console
$ terraform plan
```

```hcl
resource "aiven_kafka_topic" "topic" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${topic}"
  partitions   = 5
  replication  = 2

  config {
    local_retention_bytes = 3
    retention_bytes       = 1
  }
}
```

```diff output
error: local_retention_bytes must not be more than retention_bytes value
```

## 3. Plan an infinite retention

A retention_bytes of -1 means infinite, so any local_retention_bytes fits.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_topic" "topic" {
   project      = "${project}"
   service_name = "${service}"
   topic_name   = "${topic}"
   partitions   = 5
   replication  = 2

   config {
-    local_retention_bytes = 3
-    retention_bytes       = 1
+    local_retention_bytes = 15000000000
+    retention_bytes       = -1
   }
 }
```

```diff output
plan: + create aiven_kafka_topic.topic
```

## 4. Plan a local retention without a retention

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_topic" "topic" {
   project      = "${project}"
   service_name = "${service}"
   topic_name   = "${topic}"
   partitions   = 5
   replication  = 2

   config {
     local_retention_bytes = 15000000000
-    retention_bytes       = -1
   }
 }
```

```diff output
error: config[0].local_retention_bytes: requires retention_bytes
```
