# `aiven_kafka_schema`: backward compatibility

State from the last release keeps working, read back by the data source.

1. [Create a schema with the last release](#1-create-a-schema-with-the-last-release)
2. [Apply with the current provider](#2-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create a schema with the last release

```console
$ terraform apply -provider=latest
```

```hcl
resource "aiven_kafka_schema" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${subject}"
  compatibility_level = "FORWARD"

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

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}
```

```diff output
plan: <= read data.aiven_kafka_schema.schema
plan: + create aiven_kafka_schema.foo
state: aiven_kafka_schema.foo
  compatibility_level = "FORWARD"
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
state: data.aiven_kafka_schema.schema
  compatibility_level = "FORWARD"
  id = "${project}/${service}/${subject}"
  project = "${project}"
  schema = "{\"doc\":\"example\",\"fields\":[{\"default\":5,\"doc\":\"my test number\",\"name\":\"test\",\"namespace\":\"test\",\"type\":\"int\"}],\"name\":\"example\",\"namespace\":\"example\",\"type\":\"record\"}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${subject}"
  version = "1"
```

## 2. Apply with the current provider

The current provider reads the old state with no changes.

```console
$ terraform apply
```

```diff output
plan: no changes
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}?permanent=false
```
