variable "aiven_api_project" {}
variable "aiven_api_token" {}

variable "kafka_syd_service_name" {
  description = "Name of the Kafka service in ap-southeast-2"
  type        = string
  default     = "kafka-syd"
}

variable "kafka_useast_service_name" {
  description = "Name of the Kafka service in us-east-1"
  type        = string
  default     = "kafka-us-east"
}

variable "kafka_uswest_service_name" {
  description = "Name of the Kafka service in us-west-1"
  type        = string
  default     = "kafka-us-west"
}

variable "kafka_topic_name" {
  description = "Name of the Kafka topic in all services"
  type        = string
  default     = "topic-a"
}

variable "mirrormaker_service_name" {
  description = "Name of the MirrorMaker service"
  type        = string
  default     = "mm"
}
