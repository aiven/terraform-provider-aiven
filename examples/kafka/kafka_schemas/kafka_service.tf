# Kafka service
resource "aiven_kafka" "kafka-service1" {
  project                 = var.aiven_project
  cloud_name              = "google-europe-west1"
  plan                    = "business-4"
  service_name            = var.kafka_service_name
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    // Enables Kafka Schemas
    schema_registry = true
    kafka_version   = "3.9"
    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}


# Kafka topic
resource "aiven_kafka_topic" "kafka-topic1" {
  project      = var.aiven_project
  service_name = aiven_kafka.kafka-service1.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}
