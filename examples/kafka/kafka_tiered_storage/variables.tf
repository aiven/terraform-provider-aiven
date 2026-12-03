variable "aiven_token" {
  description = "Aiven token"
  type        = string
}

variable "aiven_project" {
  description = "Aiven project name"
  type        = string
}

variable "kafka_service_name" {
  description = "Name of the Kafka service"
  type        = string
  default     = "example-kafka-service-with-tiered-storage"
}

variable "kafka_topic_name" {
  description = "Name of the Kafka topic"
  type        = string
  default     = "sample-topic-with-tiered-storage"
}
