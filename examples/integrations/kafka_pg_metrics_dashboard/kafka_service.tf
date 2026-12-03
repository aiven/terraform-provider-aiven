# Kafka service
resource "aiven_kafka" "samplekafka" {
  project                 = var.aiven_project_name
  cloud_name              = "google-europe-west1"
  plan                    = "business-4"
  service_name            = var.kafka_service_name
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
  kafka_user_config {
    kafka_connect = true
    kafka_rest    = true
    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}

# Kafka topic
resource "aiven_kafka_topic" "sample_topic" {
  project      = var.aiven_project_name
  service_name = aiven_kafka.samplekafka.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
  config {
    retention_bytes = 1000000000
  }
}

# Kafka service user
resource "aiven_kafka_user" "kafka_a" {
  project      = var.aiven_project_name
  service_name = aiven_kafka.samplekafka.service_name
  username     = var.kafka_username
}

# Kafka ACL for the service user
resource "aiven_kafka_acl" "sample_acl" {
  project      = var.aiven_project_name
  service_name = aiven_kafka.samplekafka.service_name
  username     = "kafka_*"
  permission   = "read"
  topic        = "*"
}

# Kafka ACL for a service user whose name isn't covered by the kafka_* pattern
resource "aiven_kafka_acl" "user_acl" {
  count        = startswith(var.kafka_username, "kafka_") ? 0 : 1
  project      = var.aiven_project_name
  service_name = aiven_kafka.samplekafka.service_name
  username     = aiven_kafka_user.kafka_a.username
  permission   = "read"
  topic        = "*"
}
