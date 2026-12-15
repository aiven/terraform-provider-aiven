# `aiven_kafka_schema`: json protobuf

JSON and Protobuf schemas.

1. [Create JSON and Protobuf schemas](#1-create-json-and-protobuf-schemas)
2. [Omit the schema types](#2-omit-the-schema-types)
3. [Change a schema without its type](#3-change-a-schema-without-its-type)
4. [Destroy](#4-destroy)

## 1. Create JSON and Protobuf schemas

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
  subject_name = "${json}"
  schema_type  = "JSON"

  schema = <<EOT
    {
      "type": "object",
      "title": "example",
      "description": "example",
      "properties": {
        "test": {
          "type": "integer",
          "title": "my test number",
          "default": 5
        }
      }
    }
  EOT
}

data "aiven_kafka_schema" "schema" {
  project      = aiven_kafka_schema.foo.project
  service_name = aiven_kafka_schema.foo.service_name
  subject_name = aiven_kafka_schema.foo.subject_name

  depends_on = [aiven_kafka_schema.foo]
}

resource "aiven_kafka_schema" "bar" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${protobuf}"
  schema_type  = "PROTOBUF"

  schema = <<EOT
    syntax = "proto3";

    message Example {
      int32 test = 5;
      // Optional name: string name = 6;
    }
  EOT
}

data "aiven_kafka_schema" "schema2" {
  project      = aiven_kafka_schema.bar.project
  service_name = aiven_kafka_schema.bar.service_name
  subject_name = aiven_kafka_schema.bar.subject_name

  depends_on = [aiven_kafka_schema.bar]
}
```

```diff output
plan: <= read data.aiven_kafka_schema.schema
plan: <= read data.aiven_kafka_schema.schema2
plan: + create aiven_kafka_schema.bar
plan: + create aiven_kafka_schema.foo
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${json}/versions {"schemaType":"JSON"}
  schema:
          {
            "type": "object",
            "title": "example",
            "description": "example",
            "properties": {
              "test": {
                "type": "integer",
                "title": "my test number",
                "default": 5
              }
            }
          }
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${protobuf}/versions {"schemaType":"PROTOBUF"}
  schema:
          syntax = "proto3";

          message Example {
            int32 test = 5;
            // Optional name: string name = 6;
          }
state: aiven_kafka_schema.bar
  id = "${project}/${service}/${protobuf}"
  project = "${project}"
  schema =
          syntax = "proto3";

          message Example {
            int32 test = 5;
            // Optional name: string name = 6;
          }
  schema_type = "PROTOBUF"
  service_name = "${service}"
  subject_name = "${protobuf}"
  version = "1"
state: aiven_kafka_schema.foo
  id = "${project}/${service}/${json}"
  project = "${project}"
  schema =
          {
            "type": "object",
            "title": "example",
            "description": "example",
            "properties": {
              "test": {
                "type": "integer",
                "title": "my test number",
                "default": 5
              }
            }
          }
  schema_type = "JSON"
  service_name = "${service}"
  subject_name = "${json}"
  version = "1"
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
state: data.aiven_kafka_schema.schema
  id = "${project}/${service}/${json}"
  project = "${project}"
  schema = "{\"description\":\"example\",\"properties\":{\"test\":{\"default\":5,\"title\":\"my test number\",\"type\":\"integer\"}},\"title\":\"example\",\"type\":\"object\"}"
  schema_type = "JSON"
  service_name = "${service}"
  subject_name = "${json}"
  version = "1"
state: data.aiven_kafka_schema.schema2
  id = "${project}/${service}/${protobuf}"
  project = "${project}"
  schema =
      syntax = "proto3";

      message Example {
        int32 test = 5;
      }
  schema_type = "PROTOBUF"
  service_name = "${service}"
  subject_name = "${protobuf}"
  version = "1"
```

## 2. Omit the schema types

The SDKv2 provider never read the type, so its configs may omit it, e.g. after an import.

```console
$ terraform plan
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
   subject_name = "${json}"
   schema_type  = "JSON"

   schema = <<EOT
     {
       "type": "object",
       "title": "example",
       "description": "example",
       "properties": {
         "test": {
           "type": "integer",
           "title": "my test number",
           "default": 5
         }
       }
     }
   EOT
 }

 data "aiven_kafka_schema" "schema" {
   project      = aiven_kafka_schema.foo.project
   service_name = aiven_kafka_schema.foo.service_name
   subject_name = aiven_kafka_schema.foo.subject_name

   depends_on = [aiven_kafka_schema.foo]
 }

 resource "aiven_kafka_schema" "bar" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${protobuf}"
-  schema_type  = "PROTOBUF"

   schema = <<EOT
     syntax = "proto3";

     message Example {
       int32 test = 5;
       // Optional name: string name = 6;
     }
   EOT
 }

 data "aiven_kafka_schema" "schema2" {
   project      = aiven_kafka_schema.bar.project
   service_name = aiven_kafka_schema.bar.service_name
   subject_name = aiven_kafka_schema.bar.subject_name

   depends_on = [aiven_kafka_schema.bar]
 }
```

```diff output
plan: no changes
```

## 3. Change a schema without its type

An omitted type keeps the state's, so a schema change updates the schema in place.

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
   subject_name = "${json}"
   schema_type  = "JSON"

   schema = <<EOT
     {
       "type": "object",
       "title": "example",
       "description": "example",
       "properties": {
         "test": {
           "type": "integer",
           "title": "my test number",
           "default": 5
         }
       }
     }
   EOT
 }

 data "aiven_kafka_schema" "schema" {
   project      = aiven_kafka_schema.foo.project
   service_name = aiven_kafka_schema.foo.service_name
   subject_name = aiven_kafka_schema.foo.subject_name

   depends_on = [aiven_kafka_schema.foo]
 }

 resource "aiven_kafka_schema" "bar" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${protobuf}"
-  schema_type  = "PROTOBUF"

   schema = <<EOT
     syntax = "proto3";

     message Example {
       int32 test = 5;
-      // Optional name: string name = 6;
+      // Optional name:
+      string name = 6;
     }
   EOT
 }

 data "aiven_kafka_schema" "schema2" {
   project      = aiven_kafka_schema.bar.project
   service_name = aiven_kafka_schema.bar.service_name
   subject_name = aiven_kafka_schema.bar.subject_name

   depends_on = [aiven_kafka_schema.bar]
 }
```

```diff output
plan: <= read data.aiven_kafka_schema.schema2
plan: ~ update aiven_kafka_schema.bar
  schema:
          syntax = "proto3";

          message Example {
            int32 test = 5;
-           // Optional name: string name = 6;
+           // Optional name:
+           string name = 6;
          }
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${protobuf}/versions {"schemaType":"PROTOBUF"}
  schema:
          syntax = "proto3";

          message Example {
            int32 test = 5;
            // Optional name:
            string name = 6;
          }
state: aiven_kafka_schema.bar
  schema =
          syntax = "proto3";

          message Example {
            int32 test = 5;
-           // Optional name: string name = 6;
+           // Optional name:
+           string name = 6;
          }
- version = "1"
+ version = "2"
state: data.aiven_kafka_schema.schema2
  schema =
      syntax = "proto3";

      message Example {
        int32 test = 5;
+       // Optional name:
+       string name = 6;
      }
- version = "1"
+ version = "2"
```

## 4. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${json}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${protobuf}?permanent=false
```
