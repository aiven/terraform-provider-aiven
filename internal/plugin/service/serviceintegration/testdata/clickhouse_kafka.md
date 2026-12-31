# `aiven_service_integration`: ClickHouse tables for Kafka

Fields and a nested block removed from the items of a list. The update sends every table whole, so a
field left out of a table gets the API default. The data source shows it. The ids in the titles are
the rows of `internal/protocore/PLAN.md`.

1. [Create](#1-create)
2. [I3: remove a zero](#2-i3-remove-a-zero)
3. [I4: remove a zero and change the table](#3-i4-remove-a-zero-and-change-the-table)
4. [I10: remove a field of a nested block](#4-i10-remove-a-field-of-a-nested-block)
5. [I11: remove a nested block](#5-i11-remove-a-nested-block)
6. [Destroy](#6-destroy)

## 1. Create

`producer_request_required_acks = 0` turns the acknowledgements off. The API default is `-1`.

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "foo" {
  project      = "${project}"
  service_name = "${kafka}"
  topic_name   = "${topic}"
  partitions   = 1
  replication  = 2
}

resource "aiven_service_integration" "foo" {
  project                  = "${project}"
  integration_type         = "clickhouse_kafka"
  source_service_name      = "${kafka}"
  destination_service_name = "${clickhouse}"

  clickhouse_kafka_user_config {
    tables {
      name                           = "events"
      group_name                     = "events"
      data_format                    = "JSONEachRow"
      producer_request_required_acks = 0

      columns {
        name = "id"
        type = "UInt64"
      }

      topics {
        name = aiven_kafka_topic.foo.topic_name
      }
    }

    tables {
      name        = "orders"
      group_name  = "orders"
      data_format = "JSONEachRow"

      columns {
        name = "id"
        type = "UInt64"
      }

      topics {
        name = aiven_kafka_topic.foo.topic_name
      }

      materialized_view {
        view_name = "orders_mv"
        order_by  = ["id"]
        engine    = "ReplacingMergeTree"
      }
    }
  }
}

data "aiven_service_integration" "foo" {
  project                  = aiven_service_integration.foo.project
  integration_type         = aiven_service_integration.foo.integration_type
  source_service_name      = aiven_service_integration.foo.source_service_name
  destination_service_name = aiven_service_integration.foo.destination_service_name
}
```

```diff output
plan: <= read data.aiven_service_integration.foo
plan: + create aiven_kafka_topic.foo
plan: + create aiven_service_integration.foo
api: ServiceIntegrationCreate POST /v1/project/${project}/integration {…}
api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${kafka}/topic {"partitions":1,"replication":2,"topic_name":"${topic}"}
state: aiven_kafka_topic.foo
  id = "${project}/${kafka}/${topic}"
  partitions = "1"
  project = "${project}"
  replication = "2"
  service_name = "${kafka}"
  termination_protection = "false"
  topic_name = "${topic}"
state: aiven_service_integration.foo
  active = "true"
  clickhouse_kafka_user_config.0.tables.0.columns.0.name = "id"
  clickhouse_kafka_user_config.0.tables.0.columns.0.type = "UInt64"
  clickhouse_kafka_user_config.0.tables.0.data_format = "JSONEachRow"
  clickhouse_kafka_user_config.0.tables.0.group_name = "events"
  clickhouse_kafka_user_config.0.tables.0.name = "events"
  clickhouse_kafka_user_config.0.tables.0.producer_request_required_acks = "0"
  clickhouse_kafka_user_config.0.tables.0.topics.0.name = "${topic}"
  clickhouse_kafka_user_config.0.tables.1.columns.0.name = "id"
  clickhouse_kafka_user_config.0.tables.1.columns.0.type = "UInt64"
  clickhouse_kafka_user_config.0.tables.1.data_format = "JSONEachRow"
  clickhouse_kafka_user_config.0.tables.1.group_name = "orders"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "ReplacingMergeTree"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.order_by.0 = "id"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.view_name = "orders_mv"
  clickhouse_kafka_user_config.0.tables.1.name = "orders"
  clickhouse_kafka_user_config.0.tables.1.topics.0.name = "${topic}"
  description = "Send and receive data between Apache Kafka and ClickHouse services"
  destination_service_name = "${clickhouse}"
  destination_service_project = "${project}"
  destination_service_type = "clickhouse"
  id = "${project}/<masked-1>"
  integration_id = <masked-1>
  integration_type = "clickhouse_kafka"
  project = "${project}"
  source_service_name = "${kafka}"
  source_service_project = "${project}"
  source_service_type = "kafka"
state: data.aiven_service_integration.foo
  active = "true"
  clickhouse_kafka_user_config.0.tables.0.auto_offset_reset = "earliest"
  clickhouse_kafka_user_config.0.tables.0.auto_offset_reset_by_duration_ms = "0"
  clickhouse_kafka_user_config.0.tables.0.columns.0.name = "id"
  clickhouse_kafka_user_config.0.tables.0.columns.0.type = "UInt64"
  clickhouse_kafka_user_config.0.tables.0.data_format = "JSONEachRow"
  clickhouse_kafka_user_config.0.tables.0.date_time_input_format = "basic"
  clickhouse_kafka_user_config.0.tables.0.group_name = "events"
  clickhouse_kafka_user_config.0.tables.0.handle_error_mode = "default"
  clickhouse_kafka_user_config.0.tables.0.max_block_size = "0"
  clickhouse_kafka_user_config.0.tables.0.max_rows_per_message = "1"
  clickhouse_kafka_user_config.0.tables.0.name = "events"
  clickhouse_kafka_user_config.0.tables.0.num_consumers = "1"
  clickhouse_kafka_user_config.0.tables.0.poll_max_batch_size = "0"
  clickhouse_kafka_user_config.0.tables.0.poll_max_timeout_ms = "0"
  clickhouse_kafka_user_config.0.tables.0.producer_batch_num_messages = "10000"
  clickhouse_kafka_user_config.0.tables.0.producer_batch_size = "1000000"
  clickhouse_kafka_user_config.0.tables.0.producer_compression_codec = "none"
  clickhouse_kafka_user_config.0.tables.0.producer_compression_level = "-1"
  clickhouse_kafka_user_config.0.tables.0.producer_linger_ms = "5"
  clickhouse_kafka_user_config.0.tables.0.producer_queue_buffering_max_kbytes = "1048576"
  clickhouse_kafka_user_config.0.tables.0.producer_queue_buffering_max_messages = "100000"
  clickhouse_kafka_user_config.0.tables.0.producer_request_required_acks = "0"
  clickhouse_kafka_user_config.0.tables.0.skip_broken_messages = "0"
  clickhouse_kafka_user_config.0.tables.0.thread_per_consumer = "false"
  clickhouse_kafka_user_config.0.tables.0.topics.0.name = "${topic}"
  clickhouse_kafka_user_config.0.tables.1.auto_offset_reset = "earliest"
  clickhouse_kafka_user_config.0.tables.1.auto_offset_reset_by_duration_ms = "0"
  clickhouse_kafka_user_config.0.tables.1.columns.0.name = "id"
  clickhouse_kafka_user_config.0.tables.1.columns.0.type = "UInt64"
  clickhouse_kafka_user_config.0.tables.1.data_format = "JSONEachRow"
  clickhouse_kafka_user_config.0.tables.1.date_time_input_format = "basic"
  clickhouse_kafka_user_config.0.tables.1.group_name = "orders"
  clickhouse_kafka_user_config.0.tables.1.handle_error_mode = "default"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.database_name = "default"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "ReplacingMergeTree"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.order_by.0 = "id"
  clickhouse_kafka_user_config.0.tables.1.materialized_view.0.view_name = "orders_mv"
  clickhouse_kafka_user_config.0.tables.1.max_block_size = "0"
  clickhouse_kafka_user_config.0.tables.1.max_rows_per_message = "1"
  clickhouse_kafka_user_config.0.tables.1.name = "orders"
  clickhouse_kafka_user_config.0.tables.1.num_consumers = "1"
  clickhouse_kafka_user_config.0.tables.1.poll_max_batch_size = "0"
  clickhouse_kafka_user_config.0.tables.1.poll_max_timeout_ms = "0"
  clickhouse_kafka_user_config.0.tables.1.producer_batch_num_messages = "10000"
  clickhouse_kafka_user_config.0.tables.1.producer_batch_size = "1000000"
  clickhouse_kafka_user_config.0.tables.1.producer_compression_codec = "none"
  clickhouse_kafka_user_config.0.tables.1.producer_compression_level = "-1"
  clickhouse_kafka_user_config.0.tables.1.producer_linger_ms = "5"
  clickhouse_kafka_user_config.0.tables.1.producer_queue_buffering_max_kbytes = "1048576"
  clickhouse_kafka_user_config.0.tables.1.producer_queue_buffering_max_messages = "100000"
  clickhouse_kafka_user_config.0.tables.1.producer_request_required_acks = "-1"
  clickhouse_kafka_user_config.0.tables.1.skip_broken_messages = "0"
  clickhouse_kafka_user_config.0.tables.1.thread_per_consumer = "false"
  clickhouse_kafka_user_config.0.tables.1.topics.0.name = "${topic}"
  description = "Send and receive data between Apache Kafka and ClickHouse services"
  destination_service_name = "${clickhouse}"
  destination_service_project = "${project}"
  destination_service_type = "clickhouse"
  id = "${project}/<masked-1>"
  integration_id = <masked-1>
  integration_type = "clickhouse_kafka"
  project = "${project}"
  source_service_name = "${kafka}"
  source_service_project = "${project}"
  source_service_type = "kafka"
```

<details><summary><code>ServiceIntegrationCreate POST /v1/project/${project}/integration</code></summary>

```json
{
  "dest_service": "${clickhouse}",
  "integration_type": "clickhouse_kafka",
  "source_service": "${kafka}",
  "user_config": {
    "tables": [
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "events",
        "name": "events",
        "producer_request_required_acks": 0,
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      },
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "orders",
        "materialized_view": {
          "engine": "ReplacingMergeTree",
          "order_by": [
            "id"
          ],
          "view_name": "orders_mv"
        },
        "name": "orders",
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      }
    ]
  }
}
```

</details>

## 2. I3: remove a zero

The plan can't tell it from a zero SDKv2 stored for an unset field, so it stays.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_topic" "foo" {
   project      = "${project}"
   service_name = "${kafka}"
   topic_name   = "${topic}"
   partitions   = 1
   replication  = 2
 }

 resource "aiven_service_integration" "foo" {
   project                  = "${project}"
   integration_type         = "clickhouse_kafka"
   source_service_name      = "${kafka}"
   destination_service_name = "${clickhouse}"

   clickhouse_kafka_user_config {
     tables {
-      name                           = "events"
-      group_name                     = "events"
-      data_format                    = "JSONEachRow"
-      producer_request_required_acks = 0
+      name        = "events"
+      group_name  = "events"
+      data_format = "JSONEachRow"

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }
     }

     tables {
       name        = "orders"
       group_name  = "orders"
       data_format = "JSONEachRow"

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }

       materialized_view {
         view_name = "orders_mv"
         order_by  = ["id"]
         engine    = "ReplacingMergeTree"
       }
     }
   }
 }

 data "aiven_service_integration" "foo" {
   project                  = aiven_service_integration.foo.project
   integration_type         = aiven_service_integration.foo.integration_type
   source_service_name      = aiven_service_integration.foo.source_service_name
   destination_service_name = aiven_service_integration.foo.destination_service_name
 }
```

```diff output
plan: no changes
```

## 3. I4: remove a zero and change the table

The update sends the table anyway, so the removed field gets the default, `-1`.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "foo" {
   project      = "${project}"
   service_name = "${kafka}"
   topic_name   = "${topic}"
   partitions   = 1
   replication  = 2
 }

 resource "aiven_service_integration" "foo" {
   project                  = "${project}"
   integration_type         = "clickhouse_kafka"
   source_service_name      = "${kafka}"
   destination_service_name = "${clickhouse}"

   clickhouse_kafka_user_config {
     tables {
-      name                           = "events"
-      group_name                     = "events"
-      data_format                    = "JSONEachRow"
-      producer_request_required_acks = 0
+      name                 = "events"
+      group_name           = "events"
+      data_format          = "JSONEachRow"
+      skip_broken_messages = 1

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }
     }

     tables {
       name        = "orders"
       group_name  = "orders"
       data_format = "JSONEachRow"

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }

       materialized_view {
         view_name = "orders_mv"
         order_by  = ["id"]
         engine    = "ReplacingMergeTree"
       }
     }
   }
 }

 data "aiven_service_integration" "foo" {
   project                  = aiven_service_integration.foo.project
   integration_type         = aiven_service_integration.foo.integration_type
   source_service_name      = aiven_service_integration.foo.source_service_name
   destination_service_name = aiven_service_integration.foo.destination_service_name
 }
```

```diff output
plan: <= read data.aiven_service_integration.foo
plan: ~ update aiven_service_integration.foo
  active: true -> (known after apply)
  clickhouse_kafka_user_config[0].tables[0].producer_request_required_acks: 0 -> (known after apply)
  clickhouse_kafka_user_config[0].tables[0].skip_broken_messages: null -> 1
api: ServiceIntegrationUpdate PUT /v1/project/${project}/integration/<masked-1> {…}
state: aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.0.producer_request_required_acks = "0"
+ clickhouse_kafka_user_config.0.tables.0.skip_broken_messages = "1"
state: data.aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.0.producer_request_required_acks = "0"
+ clickhouse_kafka_user_config.0.tables.0.producer_request_required_acks = "-1"
- clickhouse_kafka_user_config.0.tables.0.skip_broken_messages = "0"
+ clickhouse_kafka_user_config.0.tables.0.skip_broken_messages = "1"
```

<details><summary><code>ServiceIntegrationUpdate PUT /v1/project/${project}/integration/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "tables": [
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "events",
        "name": "events",
        "skip_broken_messages": 1,
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      },
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "orders",
        "materialized_view": {
          "engine": "ReplacingMergeTree",
          "order_by": [
            "id"
          ],
          "view_name": "orders_mv"
        },
        "name": "orders",
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      }
    ]
  }
}
```

</details>

## 4. I10: remove a field of a nested block

`engine` gets the default, `MergeTree`.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "foo" {
   project      = "${project}"
   service_name = "${kafka}"
   topic_name   = "${topic}"
   partitions   = 1
   replication  = 2
 }

 resource "aiven_service_integration" "foo" {
   project                  = "${project}"
   integration_type         = "clickhouse_kafka"
   source_service_name      = "${kafka}"
   destination_service_name = "${clickhouse}"

   clickhouse_kafka_user_config {
     tables {
       name                 = "events"
       group_name           = "events"
       data_format          = "JSONEachRow"
       skip_broken_messages = 1

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }
     }

     tables {
       name        = "orders"
       group_name  = "orders"
       data_format = "JSONEachRow"

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }

       materialized_view {
         view_name = "orders_mv"
         order_by  = ["id"]
-        engine    = "ReplacingMergeTree"
       }
     }
   }
 }

 data "aiven_service_integration" "foo" {
   project                  = aiven_service_integration.foo.project
   integration_type         = aiven_service_integration.foo.integration_type
   source_service_name      = aiven_service_integration.foo.source_service_name
   destination_service_name = aiven_service_integration.foo.destination_service_name
 }
```

```diff output
plan: <= read data.aiven_service_integration.foo
plan: ~ update aiven_service_integration.foo
  clickhouse_kafka_user_config[0].tables[1].materialized_view[0].engine: "ReplacingMergeTree" -> (known after apply)
api: ServiceIntegrationUpdate PUT /v1/project/${project}/integration/<masked-1> {…}
state: aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "ReplacingMergeTree"
state: data.aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "ReplacingMergeTree"
+ clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "MergeTree"
```

<details><summary><code>ServiceIntegrationUpdate PUT /v1/project/${project}/integration/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "tables": [
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "events",
        "name": "events",
        "skip_broken_messages": 1,
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      },
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "orders",
        "materialized_view": {
          "order_by": [
            "id"
          ],
          "view_name": "orders_mv"
        },
        "name": "orders",
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      }
    ]
  }
}
```

</details>

## 5. I11: remove a nested block

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_topic" "foo" {
   project      = "${project}"
   service_name = "${kafka}"
   topic_name   = "${topic}"
   partitions   = 1
   replication  = 2
 }

 resource "aiven_service_integration" "foo" {
   project                  = "${project}"
   integration_type         = "clickhouse_kafka"
   source_service_name      = "${kafka}"
   destination_service_name = "${clickhouse}"

   clickhouse_kafka_user_config {
     tables {
       name                 = "events"
       group_name           = "events"
       data_format          = "JSONEachRow"
       skip_broken_messages = 1

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }
     }

     tables {
       name        = "orders"
       group_name  = "orders"
       data_format = "JSONEachRow"

       columns {
         name = "id"
         type = "UInt64"
       }

       topics {
         name = aiven_kafka_topic.foo.topic_name
       }
-
-      materialized_view {
-        view_name = "orders_mv"
-        order_by  = ["id"]
-      }
     }
   }
 }

 data "aiven_service_integration" "foo" {
   project                  = aiven_service_integration.foo.project
   integration_type         = aiven_service_integration.foo.integration_type
   source_service_name      = aiven_service_integration.foo.source_service_name
   destination_service_name = aiven_service_integration.foo.destination_service_name
 }
```

```diff output
plan: <= read data.aiven_service_integration.foo
plan: ~ update aiven_service_integration.foo
  active: true -> (known after apply)
  clickhouse_kafka_user_config[0].tables[1].materialized_view[0].order_by[0]: "id" -> null
  clickhouse_kafka_user_config[0].tables[1].materialized_view[0].view_name: "orders_mv" -> null
api: ServiceIntegrationUpdate PUT /v1/project/${project}/integration/<masked-1> {…}
state: aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.order_by.0 = "id"
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.view_name = "orders_mv"
state: data.aiven_service_integration.foo
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.database_name = "default"
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.engine = "MergeTree"
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.order_by.0 = "id"
- clickhouse_kafka_user_config.0.tables.1.materialized_view.0.view_name = "orders_mv"
```

<details><summary><code>ServiceIntegrationUpdate PUT /v1/project/${project}/integration/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "tables": [
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "events",
        "name": "events",
        "skip_broken_messages": 1,
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      },
      {
        "columns": [
          {
            "name": "id",
            "type": "UInt64"
          }
        ],
        "data_format": "JSONEachRow",
        "group_name": "orders",
        "name": "orders",
        "topics": [
          {
            "name": "${topic}"
          }
        ]
      }
    ]
  }
}
```

</details>

## 6. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceIntegrationDelete DELETE /v1/project/${project}/integration/<masked-1>
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${kafka}/topic/${topic}
```
