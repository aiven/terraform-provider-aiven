# `aiven_kafka_topic`: backward compatibility

State and configs from the last SDKv2 release keep working: numbers written as strings and a max
int64 config value.

1. [Create a topic with the last SDKv2 release](#1-create-a-topic-with-the-last-sdkv2-release)
2. [Apply with the current provider](#2-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create a topic with the last SDKv2 release

```console
$ terraform apply -provider=4.56.0
```

```hcl
resource "aiven_kafka_topic" "test" {
  project                = "${project}"
  service_name           = "${service}"
  topic_name             = "${topic}"
  partitions             = 3
  replication            = 2
  topic_description      = "Test topic for backward compatibility"
  termination_protection = false

  tag {
    key   = "environment"
    value = "test"
  }

  tag {
    key   = "purpose"
    value = "backward-compat-testing"
  }

  config {
    cleanup_policy                 = "delete"
    compression_type               = "producer"
    retention_ms                   = "604800000"
    retention_bytes                = "1073741824"
    min_insync_replicas            = "1"
    max_message_bytes              = "1048576"
    message_timestamp_type         = "CreateTime"
    unclean_leader_election_enable = false
    preallocate                    = false
    segment_bytes                  = "536870912"
    message_timestamp_after_max_ms = "9223372036854775807"
  }
}
```

```diff output
plan: + create aiven_kafka_topic.test
state: aiven_kafka_topic.test
  config.0.cleanup_policy = "delete"
  config.0.compression_type = "producer"
  config.0.diskless_enable = "false"
  config.0.max_message_bytes = "1048576"
  config.0.message_downconversion_enable = "false"
  config.0.message_timestamp_after_max_ms = "9223372036854775807"
  config.0.message_timestamp_type = "CreateTime"
  config.0.min_cleanable_dirty_ratio = "0"
  config.0.min_insync_replicas = "1"
  config.0.preallocate = "false"
  config.0.remote_storage_enable = "false"
  config.0.retention_bytes = "1073741824"
  config.0.retention_ms = "604800000"
  config.0.segment_bytes = "536870912"
  config.0.unclean_leader_election_enable = "false"
  id = "${project}/${service}/${topic}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  tag.0.key = "environment"
  tag.0.value = "test"
  tag.1.key = "purpose"
  tag.1.value = "backward-compat-testing"
  termination_protection = "false"
  topic_description = "Test topic for backward compatibility"
  topic_name = "${topic}"
```

## 2. Apply with the current provider

The current provider reads the old state with no changes.

```console
$ terraform apply
```

```diff output
plan: no changes
state: aiven_kafka_topic.test
- config.0.message_downconversion_enable = "false"
- config.0.min_cleanable_dirty_ratio = "0"
+ config.0.min_cleanable_dirty_ratio = "0.5"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${topic}
```
