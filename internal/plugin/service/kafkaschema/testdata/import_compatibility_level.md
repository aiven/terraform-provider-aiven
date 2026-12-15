# `aiven_kafka_schema`: import compatibility level

An import reads the subject's compatibility level, so it doesn't show in the next plan.

1. [Create a schema with a compatibility level](#1-create-a-schema-with-a-compatibility-level)
2. [Import it](#2-import-it)
3. [Destroy](#3-destroy)

## 1. Create a schema with a compatibility level

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema" "schema" {
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${subject}"
  compatibility_level = "FULL_TRANSITIVE"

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
```

```diff output
plan: + create aiven_kafka_schema.schema
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}/versions {}
  schema:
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
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${subject} {"compatibility":"FULL_TRANSITIVE"}
state: aiven_kafka_schema.schema
  compatibility_level = "FULL_TRANSITIVE"
  id = "${project}/${service}/${subject}"
  project = "${project}"
  schema =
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
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${subject}"
  version = "1"
```

## 2. Import it

```console
$ terraform import aiven_kafka_schema.schema
```

```diff output
import: aiven_kafka_schema ${project}/${service}/${subject}
  compatibility_level = "FULL_TRANSITIVE"
  id = "${project}/${service}/${subject}"
  project = "${project}"
  schema = "{\"doc\":\"example\",\"fields\":[{\"default\":5,\"doc\":\"my test number\",\"name\":\"test\",\"namespace\":\"test\",\"type\":\"int\"}],\"name\":\"example\",\"namespace\":\"example\",\"type\":\"record\"}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${subject}"
  version = "1"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}?permanent=false
```
