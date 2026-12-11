# `aiven_kafka_schema`: basic

An AVRO schema evolves: a compatible change adds a version, an incompatible one fails.

Record the outputs with:

```sh
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkaschema task test-acc -- -run TestAccAivenKafkaSchema
```

1. [Create an AVRO schema](#1-create-an-avro-schema)
2. [Add a compatible field](#2-add-a-compatible-field)
3. [Go back to version 1](#3-go-back-to-version-1)
4. [Change a field type](#4-change-a-field-type)
5. [Destroy](#5-destroy)

## 1. Create an AVRO schema

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${subject}"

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
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}/versions {}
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
state: aiven_kafka_schema.foo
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
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
state: data.aiven_kafka_schema.schema
  id = "${project}/${service}/${subject}"
  project = "${project}"
  schema = "{\"doc\":\"example\",\"fields\":[{\"default\":5,\"doc\":\"my test number\",\"name\":\"test\",\"namespace\":\"test\",\"type\":\"int\"}],\"name\":\"example\",\"namespace\":\"example\",\"type\":\"record\"}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${subject}"
  version = "1"
```

## 2. Add a compatible field

A compatible change registers version 2.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "foo" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${subject}"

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
+        },
+        {
+          "default": "str",
+          "doc": "my test string",
+          "name": "test_2",
+          "namespace": "test",
+          "type": "string"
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
plan: ~ update aiven_kafka_schema.foo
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
+             },
+             {
+               "default": "str",
+               "doc": "my test string",
+               "name": "test_2",
+               "namespace": "test",
+               "type": "string"
              }
            ],
            "name": "example",
            "namespace": "example",
            "type": "record"
          }
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}/versions {"schemaType":"AVRO"}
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
              },
              {
                "default": "str",
                "doc": "my test string",
                "name": "test_2",
                "namespace": "test",
                "type": "string"
              }
            ],
            "name": "example",
            "namespace": "example",
            "type": "record"
          }
state: aiven_kafka_schema.foo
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
+             },
+             {
+               "default": "str",
+               "doc": "my test string",
+               "name": "test_2",
+               "namespace": "test",
+               "type": "string"
              }
            ],
            "name": "example",
            "namespace": "example",
            "type": "record"
          }
- version = "1"
+ version = "2"
state: data.aiven_kafka_schema.schema
- schema = "{\"doc\":\"example\",\"fields\":[{\"default\":5,\"doc\":\"my test number\",\"name\":\"test\",\"namespace\":\"test\",\"type\":\"int\"}],\"name\":\"example\",\"namespace\":\"example\",\"type\":\"record\"}"
+ schema = "{\"doc\":\"example\",\"fields\":[{\"default\":5,\"doc\":\"my test number\",\"name\":\"test\",\"namespace\":\"test\",\"type\":\"int\"},{\"default\":\"str\",\"doc\":\"my test string\",\"name\":\"test_2\",\"namespace\":\"test\",\"type\":\"string\"}],\"name\":\"example\",\"namespace\":\"example\",\"type\":\"record\"}"
- version = "1"
+ version = "2"
```

## 3. Go back to version 1

Going back registers nothing new: the registry has the old schema.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "foo" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${subject}"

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
-        },
-        {
-          "default": "str",
-          "doc": "my test string",
-          "name": "test_2",
-          "namespace": "test",
-          "type": "string"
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
plan: ~ update aiven_kafka_schema.foo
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
-             },
-             {
-               "default": "str",
-               "doc": "my test string",
-               "name": "test_2",
-               "namespace": "test",
-               "type": "string"
              }
            ],
            "name": "example",
            "namespace": "example",
            "type": "record"
          }
  version: 2 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}/versions {"schemaType":"AVRO"}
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
state: aiven_kafka_schema.foo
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
-             },
-             {
-               "default": "str",
-               "doc": "my test string",
-               "name": "test_2",
-               "namespace": "test",
-               "type": "string"
              }
            ],
            "name": "example",
            "namespace": "example",
            "type": "record"
          }
- version = "2"
+ version = "1"
```

## 4. Change a field type

A field type change breaks BACKWARD compatibility.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "foo" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${subject}"

   schema = <<EOT
     {
       "doc": "example",
       "fields": [
         {
-          "default": 5,
+          "default": "foo",
-          "doc": "my test number",
+          "doc": "my test string",
           "name": "test",
           "namespace": "test",
-          "type": "int"
+          "type": "string"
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
error: subject "${subject}": schema is not compatible with previous version
```

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete /v1/project/${project}/service/${service}/kafka/schema/subjects/${subject}?permanent=false
```
