# `aiven_kafka_schema`: validation

Plan-time checks, for a service that doesn't exist.

1. [Plan an enum without a name](#1-plan-an-enum-without-a-name)
2. [Plan a schema with references](#2-plan-a-schema-with-references)

## 1. Plan an enum without a name

An AVRO enum needs a name.

```console
$ terraform plan
```

```hcl
resource "aiven_kafka_schema" "foo" {
  project      = "${project}"
  service_name = "${missing}"
  subject_name = "baz"

  schema = <<EOT
    {
      "name": "foo",
      "type": "record",
      "fields": [
        {
          "name": "foo",
          "type": "enum",
          "symbols": ["foo", "bar"]
        }
      ]
    }
  EOT
}
```

```diff output
error: schema validation error: avro: unknown type: enum
```

## 2. Plan a schema with references

A schema with references plans, though the referenced type is unknown here.

```console
$ terraform plan
```

```hcl
resource "aiven_kafka_schema" "dep" {
  project      = "${project}"
  service_name = "${missing}"
  subject_name = "${dep}"
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = "${ref}"
    version = 1
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "ref",
          "type": "io.aiven.RefRecord"
        }
      ]
    }
  EOT
}
```

```diff output
plan: + create aiven_kafka_schema.dep
```
