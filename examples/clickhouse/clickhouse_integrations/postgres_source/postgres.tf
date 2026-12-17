# Postgres service based in GCP US East
resource "aiven_pg" "postgres" {
  project                 = data.aiven_project.clickhouse_postgres_source.project
  service_name            = var.postgres_service_name
  cloud_name              = "google-us-east4"
  plan                    = "business-8" # Primary and read replica
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}

resource "aiven_pg_database" "suppliers_dims" {
  project       = data.aiven_project.clickhouse_postgres_source.project
  service_name  = aiven_pg.postgres.service_name
  database_name = "suppliers_dims"
}

resource "aiven_pg_database" "inventory_facts" {
  project       = data.aiven_project.clickhouse_postgres_source.project
  service_name  = aiven_pg.postgres.service_name
  database_name = "inventory_facts"
}

resource "aiven_pg_database" "order_events" {
  project       = data.aiven_project.clickhouse_postgres_source.project
  service_name  = aiven_pg.postgres.service_name
  database_name = "order_events"
}
