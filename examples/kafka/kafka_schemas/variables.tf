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
  default     = "kafka-service1"
}

variable "kafka_topic_name" {
  description = "Name of the Kafka topic"
  type        = string
  default     = "test-kafka-topic1"
}

variable "kafka_schema_1_subject_name" {
  description = "Subject name of the inline Kafka schema"
  type        = string
  default     = "kafka-schema1"
}

variable "kafka_schema_2_subject_name" {
  description = "Subject name of the external Kafka schema"
  type        = string
  default     = "kafka-schema2"
}
