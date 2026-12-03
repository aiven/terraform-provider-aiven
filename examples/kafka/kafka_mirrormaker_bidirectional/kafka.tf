###
###  KAFKA
###
resource "aiven_kafka" "kafka-ue1" {
  project      = var.aiven_api_project
  cloud_name   = "aws-us-east-1"
  plan         = "business-4"
  service_name = var.kafka_ue1_service_name

  kafka_user_config {
    kafka_version = "3.9"
    kafka_rest    = "true"
  }
}

resource "aiven_kafka" "kafka-uw2" {
  project      = var.aiven_api_project
  cloud_name   = "aws-us-west-2"
  plan         = "business-4"
  service_name = var.kafka_uw2_service_name

  kafka_user_config {
    kafka_version = "3.9"
    kafka_rest    = "true"
  }
}

###
###  TOPICS
###
resource "aiven_kafka_topic" "topic-a-ue1" {
  project      = var.aiven_api_project
  service_name = aiven_kafka.kafka-ue1.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}

resource "aiven_kafka_topic" "topic-a-uw2" {
  project      = var.aiven_api_project
  service_name = aiven_kafka.kafka-uw2.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}
