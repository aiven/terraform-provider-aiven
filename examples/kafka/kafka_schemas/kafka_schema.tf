# Kafka Schema global configuration
resource "aiven_kafka_schema_configuration" "config" {
  project             = var.aiven_project
  service_name        = aiven_kafka.kafka-service1.service_name
  compatibility_level = "BACKWARD"
}

# Kafka Schema
resource "aiven_kafka_schema" "kafka-schema1" {
  project      = var.aiven_project
  service_name = aiven_kafka.kafka-service1.service_name
  subject_name = var.kafka_schema_1_subject_name

  schema = <<EOT
    {
      "doc": "example",
      "fields": [
        {
          "default": 5,
          "doc": "my test number",
          "name": "test",
          "namespace": "test",
          "type": "int"
        }
      ],
      "name": "example",
      "namespace": "example",
      "type": "record"
    }
  EOT
}

# External schema file
resource "aiven_kafka_schema" "kafka-schema2" {
  project      = var.aiven_project
  service_name = aiven_kafka.kafka-service1.service_name
  subject_name = var.kafka_schema_2_subject_name

  schema = file("${path.module}/external_schema.avsc")
}
