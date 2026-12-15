# `aiven_kafka_topic`: basic

Topics with config, tags, a description and an owner group, read back by data sources.

1. [Create topics and read them back](#1-create-topics-and-read-them-back)
2. [Destroy](#2-destroy)

## 1. Create topics and read them back

foo_strings writes every number as a string, as configs for the SDKv2 provider did, and must
round-trip without drift. The max int64 values must not overflow. The data source of bar shows the
Kafka defaults, though bar sets no config.

```console
$ terraform apply
```

```hcl
resource "aiven_organization_user_group" "owners" {
  organization_id = "${organization_id}"
  name            = "${group}"
  description     = "test"
}

resource "aiven_kafka_topic" "foo" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${foo}"
  partitions   = 3
  replication  = 2

  tag {
    key   = "environment"
    value = "test"
  }

  tag {
    key   = "owner"
    value = "tf-acc"
  }

  config {
    flush_ms                        = 10
    cleanup_policy                  = "compact"
    min_cleanable_dirty_ratio       = 0.01
    delete_retention_ms             = 50000
    retention_bytes                 = 1234
    segment_bytes                   = 1610612736
    message_timestamp_after_max_ms  = 9223372036854775807
    message_timestamp_before_max_ms = 9223372036854775807
  }
}

resource "aiven_kafka_topic" "foo_strings" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${foo_strings}"
  partitions   = "3"
  replication  = "2"

  config {
    flush_ms                        = "10"
    cleanup_policy                  = "compact"
    min_cleanable_dirty_ratio       = "0.01"
    delete_retention_ms             = "50000"
    retention_bytes                 = "1234"
    segment_bytes                   = "1610612736"
    message_timestamp_after_max_ms  = "9223372036854775807"
    message_timestamp_before_max_ms = "9223372036854775807"
  }
}

data "aiven_kafka_topic" "foo" {
  project      = aiven_kafka_topic.foo.project
  service_name = aiven_kafka_topic.foo.service_name
  topic_name   = aiven_kafka_topic.foo.topic_name
}

resource "aiven_kafka_topic" "bar" {
  project             = "${project}"
  service_name        = "${service}"
  topic_name          = "${bar}"
  topic_description   = "Orders, keyed by customer"
  owner_user_group_id = aiven_organization_user_group.owners.group_id
  partitions          = 3
  replication         = 2
}

data "aiven_kafka_topic" "bar" {
  project      = aiven_kafka_topic.bar.project
  service_name = aiven_kafka_topic.bar.service_name
  topic_name   = aiven_kafka_topic.bar.topic_name
}
```

```diff output
plan: <= read data.aiven_kafka_topic.bar
plan: <= read data.aiven_kafka_topic.foo
plan: + create aiven_kafka_topic.bar
plan: + create aiven_kafka_topic.foo
plan: + create aiven_kafka_topic.foo_strings
plan: + create aiven_organization_user_group.owners
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {…}
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {…}
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {…}
api: UserGroupCreate POST /v1/organization/${organization_id}/user-groups {"description":"test","user_group_name":"${group}"}
state: aiven_kafka_topic.bar
  id = "${project}/${service}/${bar}"
  owner_user_group_id = <masked-1>
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_description = "Orders, keyed by customer"
  topic_name = "${bar}"
state: aiven_kafka_topic.foo
  config.0.cleanup_policy = "compact"
  config.0.delete_retention_ms = "50000"
  config.0.flush_ms = "10"
  config.0.message_timestamp_after_max_ms = "9223372036854775807"
  config.0.message_timestamp_before_max_ms = "9223372036854775807"
  config.0.min_cleanable_dirty_ratio = "0.01"
  config.0.retention_bytes = "1234"
  config.0.segment_bytes = "1610612736"
  id = "${project}/${service}/${foo}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  tag.0.key = "environment"
  tag.0.value = "test"
  tag.1.key = "owner"
  tag.1.value = "tf-acc"
  termination_protection = "false"
  topic_name = "${foo}"
state: aiven_kafka_topic.foo_strings
  config.0.cleanup_policy = "compact"
  config.0.delete_retention_ms = "50000"
  config.0.flush_ms = "10"
  config.0.message_timestamp_after_max_ms = "9223372036854775807"
  config.0.message_timestamp_before_max_ms = "9223372036854775807"
  config.0.min_cleanable_dirty_ratio = "0.01"
  config.0.retention_bytes = "1234"
  config.0.segment_bytes = "1610612736"
  id = "${project}/${service}/${foo_strings}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_name = "${foo_strings}"
state: aiven_organization_user_group.owners
  create_time = <set>
  description = "test"
  group_id = <masked-1>
  id = "${organization_id}/<masked-1>"
  managed_by_scim = "false"
  name = "${group}"
  organization_id = "${organization_id}"
  update_time = <set>
state: data.aiven_kafka_topic.bar
  config.0.cleanup_policy = "delete"
  config.0.compression_type = "producer"
  config.0.delete_retention_ms = "86400000"
  config.0.diskless_enable = "false"
  config.0.file_delete_delay_ms = "60000"
  config.0.flush_messages = "9223372036854775807"
  config.0.flush_ms = "9223372036854775807"
  config.0.index_interval_bytes = "4096"
  config.0.local_retention_bytes = "-2"
  config.0.local_retention_ms = "-2"
  config.0.max_compaction_lag_ms = "9223372036854775807"
  config.0.max_message_bytes = "1048588"
  config.0.message_timestamp_after_max_ms = "3600000"
  config.0.message_timestamp_before_max_ms = "9223372036854775807"
  config.0.message_timestamp_type = "CreateTime"
  config.0.min_cleanable_dirty_ratio = "0.5"
  config.0.min_compaction_lag_ms = "0"
  config.0.min_insync_replicas = "1"
  config.0.preallocate = "false"
  config.0.remote_storage_enable = "false"
  config.0.retention_bytes = "-1"
  config.0.retention_ms = "604800000"
  config.0.segment_bytes = "1073741824"
  config.0.segment_index_bytes = "10485760"
  config.0.segment_jitter_ms = "0"
  config.0.segment_ms = "604800000"
  config.0.unclean_leader_election_enable = "false"
  id = "${project}/${service}/${bar}"
  owner_user_group_id = <masked-1>
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  topic_description = "Orders, keyed by customer"
  topic_name = "${bar}"
state: data.aiven_kafka_topic.foo
  config.0.cleanup_policy = "compact"
  config.0.compression_type = "producer"
  config.0.delete_retention_ms = "50000"
  config.0.diskless_enable = "false"
  config.0.file_delete_delay_ms = "60000"
  config.0.flush_messages = "9223372036854775807"
  config.0.flush_ms = "10"
  config.0.index_interval_bytes = "4096"
  config.0.local_retention_bytes = "-2"
  config.0.local_retention_ms = "-2"
  config.0.max_compaction_lag_ms = "9223372036854775807"
  config.0.max_message_bytes = "1048588"
  config.0.message_timestamp_after_max_ms = "9223372036854775807"
  config.0.message_timestamp_before_max_ms = "9223372036854775807"
  config.0.message_timestamp_type = "CreateTime"
  config.0.min_cleanable_dirty_ratio = "0.01"
  config.0.min_compaction_lag_ms = "0"
  config.0.min_insync_replicas = "1"
  config.0.preallocate = "false"
  config.0.remote_storage_enable = "false"
  config.0.retention_bytes = "1234"
  config.0.retention_ms = "604800000"
  config.0.segment_bytes = "1610612736"
  config.0.segment_index_bytes = "10485760"
  config.0.segment_jitter_ms = "0"
  config.0.segment_ms = "604800000"
  config.0.unclean_leader_election_enable = "false"
  id = "${project}/${service}/${foo}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  tag.0.key = "environment"
  tag.0.value = "test"
  tag.1.key = "owner"
  tag.1.value = "tf-acc"
  topic_name = "${foo}"
```

<details><summary><code>ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic</code></summary>

```json
{
  "config": {
    "cleanup_policy": "compact",
    "delete_retention_ms": 50000,
    "flush_ms": 10,
    "message_timestamp_after_max_ms": 9223372036854775807,
    "message_timestamp_before_max_ms": 9223372036854775807,
    "min_cleanable_dirty_ratio": 0.01,
    "retention_bytes": 1234,
    "segment_bytes": 1610612736
  },
  "partitions": 3,
  "replication": 2,
  "tags": [
    {
      "key": "environment",
      "value": "test"
    },
    {
      "key": "owner",
      "value": "tf-acc"
    }
  ],
  "topic_name": "${foo}"
}
```

</details>

<details><summary><code>ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic</code></summary>

```json
{
  "config": {
    "cleanup_policy": "compact",
    "delete_retention_ms": 50000,
    "flush_ms": 10,
    "message_timestamp_after_max_ms": 9223372036854775807,
    "message_timestamp_before_max_ms": 9223372036854775807,
    "min_cleanable_dirty_ratio": 0.01,
    "retention_bytes": 1234,
    "segment_bytes": 1610612736
  },
  "partitions": 3,
  "replication": 2,
  "topic_name": "${foo_strings}"
}
```

</details>

<details><summary><code>ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic</code></summary>

```json
{
  "owner_user_group_id": "<masked-1>",
  "partitions": 3,
  "replication": 2,
  "topic_description": "Orders, keyed by customer",
  "topic_name": "${bar}"
}
```

</details>

## 2. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${bar}
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${foo_strings}
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${foo}
api: UserGroupDelete DELETE /v1/organization/${organization_id}/user-groups/<masked-1>
```
