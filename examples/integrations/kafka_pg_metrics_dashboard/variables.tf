variable "aiven_token" {
  description = "Aiven token"
  type        = string
}

variable "aiven_project_name" {
  description = "Aiven project name"
  type        = string
}

variable "kafka_service_name" {
  description = "Name of the Kafka service"
  type        = string
  default     = "sample-kafka"
}

variable "kafka_topic_name" {
  description = "Name of the Kafka topic"
  type        = string
  default     = "sample_topic"
}

variable "kafka_username" {
  description = "Name of the Kafka service user"
  type        = string
  default     = "kafka_a"
}

variable "postgres_service_name" {
  description = "Name of the PostgreSQL service"
  type        = string
  default     = "sample-pg"
}

variable "postgres_database_name" {
  description = "Name of the PostgreSQL database"
  type        = string
  default     = "sample_db"
}

variable "postgres_username" {
  description = "Name of the PostgreSQL service user"
  type        = string
  default     = "sampleuser"
}

variable "postgres_pool_name" {
  description = "Name of the PostgreSQL connection pool"
  type        = string
  default     = "samplepool"
}

variable "grafana_service_name" {
  description = "Name of the Grafana service"
  type        = string
  default     = "samplegrafana"
}

variable "thanos_service_name" {
  description = "Name of the Thanos service"
  type        = string
  default     = "sample-thanos"
}
