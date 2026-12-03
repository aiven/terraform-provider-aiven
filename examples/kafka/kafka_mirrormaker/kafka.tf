resource "aiven_kafka" "source" {
  project                 = var.aiven_project
  cloud_name              = "google-europe-west1"
  plan                    = "business-4"
  service_name            = var.source_kafka_service_name
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    kafka_version = "3.9"
    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}

resource "aiven_kafka_topic" "source" {
  project      = var.aiven_project
  service_name = aiven_kafka.source.service_name
  topic_name   = var.source_kafka_topic_name
  partitions   = 3
  replication  = 2
}

resource "aiven_kafka" "target" {
  project                 = var.aiven_project
  cloud_name              = "google-europe-west1"
  plan                    = "business-4"
  service_name            = var.target_kafka_service_name
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    kafka_version = "3.9"
    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}

resource "aiven_kafka_topic" "target" {
  project      = var.aiven_project
  service_name = aiven_kafka.target.service_name
  topic_name   = var.target_kafka_topic_name
  partitions   = 3
  replication  = 2
}
