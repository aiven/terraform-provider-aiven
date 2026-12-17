variable "aiven_api_token" {
  description = "Aiven API token"
  type        = string
}

variable "aiven_project" {
  description = "Aiven project name"
  type        = string
}

variable "clickhouse_service_name" {
  description = "Name of the ClickHouse service"
  type        = string
  default     = "clickhouse-gcp-us"
}

variable "postgres_service_name" {
  description = "Name of the PostgreSQL service"
  type        = string
  default     = "postgres-gcp-us"
}
