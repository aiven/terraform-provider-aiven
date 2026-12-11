###
###  KAFKA
###
resource "aiven_kafka" "kafka-syd" {
  project      = var.aiven_api_project
  cloud_name   = "aws-ap-southeast-2"
  plan         = "business-4"
  service_name = var.kafka_syd_service_name

  kafka_user_config {
    kafka_version = "3.9"
    kafka_rest    = true
  }
}

resource "aiven_kafka" "kafka-useast" {
  project      = var.aiven_api_project
  cloud_name   = "aws-us-east-1"
  plan         = "business-4"
  service_name = var.kafka_useast_service_name

  kafka_user_config {
    kafka_version = "3.9"
    kafka_rest    = true
  }
}

resource "aiven_kafka" "kafka-uswest" {
  project      = var.aiven_api_project
  cloud_name   = "aws-us-west-1"
  plan         = "business-4"
  service_name = var.kafka_uswest_service_name

  kafka_user_config {
    kafka_version = "3.9"
    kafka_rest    = true
  }
}

###
###  TOPICS
###
resource "aiven_kafka_topic" "topic-a-syd" {
  project      = var.aiven_api_project
  service_name = aiven_kafka.kafka-syd.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}

resource "aiven_kafka_topic" "topic-a-useast" {
  project      = var.aiven_api_project
  service_name = aiven_kafka.kafka-useast.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}

resource "aiven_kafka_topic" "topic-a-uswest" {
  project      = var.aiven_api_project
  service_name = aiven_kafka.kafka-uswest.service_name
  topic_name   = var.kafka_topic_name
  partitions   = 3
  replication  = 2
}
