variable "aiven_token" {
  description = "Aiven token"
  type        = string
}

variable "aiven_project" {
  description = "Aiven project name"
  type        = string
}

variable "source_kafka_service_name" {
  description = "Name of the source Kafka service"
  type        = string
  default     = "source"
}

variable "source_kafka_topic_name" {
  description = "Name of the source Kafka topic"
  type        = string
  default     = "topic-a"
}

variable "target_kafka_service_name" {
  description = "Name of the target Kafka service"
  type        = string
  default     = "target"
}

variable "target_kafka_topic_name" {
  description = "Name of the target Kafka topic"
  type        = string
  default     = "topic-b"
}

variable "mirrormaker_service_name" {
  description = "Name of the MirrorMaker service"
  type        = string
  default     = "mm"
}
