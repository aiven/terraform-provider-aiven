# Project where the services are created
data "aiven_project" "clickhouse_kafka_source" {
  project = var.aiven_project
}
