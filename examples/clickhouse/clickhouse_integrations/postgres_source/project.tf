// Project where the services are created
data "aiven_project" "clickhouse_postgres_source" {
  project = var.aiven_project
}
