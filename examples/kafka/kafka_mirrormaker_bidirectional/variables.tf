variable "aiven_api_project" {}
variable "aiven_api_token" {}

variable "kafka_ue1_service_name" {
  description = "Name of the Kafka service in us-east-1"
  type        = string
  default     = "kafka-ue1"
}

variable "kafka_uw2_service_name" {
  description = "Name of the Kafka service in us-west-2"
  type        = string
  default     = "kafka-uw2"
}

variable "kafka_topic_name" {
  description = "Name of the Kafka topic in both services"
  type        = string
  default     = "topic-a"
}

variable "mirrormaker_service_name" {
  description = "Name of the MirrorMaker service"
  type        = string
  default     = "mm"
}
