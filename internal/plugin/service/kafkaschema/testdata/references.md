# `aiven_kafka_schema`: references

Schemas that reference others: Protobuf imports, then AVRO named types.

1. [Create Protobuf schemas with an import](#1-create-protobuf-schemas-with-an-import)
2. [Replace them with AVRO schemas](#2-replace-them-with-avro-schemas)
3. [Add a compatible field](#3-add-a-compatible-field)
4. [Plan an incompatible change](#4-plan-an-incompatible-change)
5. [Apply the incompatible change](#5-apply-the-incompatible-change)
6. [Destroy](#6-destroy)

## 1. Create Protobuf schemas with an import

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "NONE"
}

resource "aiven_kafka_schema" "ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${ref}.proto"
  schema_type  = "PROTOBUF"

  schema = <<EOT
syntax = "proto3";

message OtherRecord {
  int32 other_id = 1;
}
EOT
}

resource "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${dep}"
  schema_type  = "PROTOBUF"

  references {
    name    = "${ref}.proto"
    subject = aiven_kafka_schema.ref.subject_name
    version = aiven_kafka_schema.ref.version
  }

  schema = <<EOT
syntax = "proto3";
import "${ref}.proto";

message MyRecord {
  string f1 = 1;
  OtherRecord f2 = 2;
}
EOT
}

data "aiven_kafka_schema" "dep" {
  project      = aiven_kafka_schema.dep.project
  service_name = aiven_kafka_schema.dep.service_name
  subject_name = aiven_kafka_schema.dep.subject_name
}
```

```diff output
plan: <= read data.aiven_kafka_schema.dep
plan: + create aiven_kafka_schema.dep
plan: + create aiven_kafka_schema.ref
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"NONE"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}/versions {…}
  schema:
      syntax = "proto3";
      import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
        OtherRecord f2 = 2;
      }
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}.proto/versions {"schemaType":"PROTOBUF"}
  schema:
      syntax = "proto3";

      message OtherRecord {
        int32 other_id = 1;
      }
state: aiven_kafka_schema.dep
  id = "${project}/${service}/${dep}"
  project = "${project}"
  references.0.name = "${ref}.proto"
  references.0.subject = "${ref}.proto"
  references.0.version = "1"
  schema =
      syntax = "proto3";
      import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
        OtherRecord f2 = 2;
      }
  schema_type = "PROTOBUF"
  service_name = "${service}"
  subject_name = "${dep}"
  version = "1"
state: aiven_kafka_schema.ref
  id = "${project}/${service}/${ref}.proto"
  project = "${project}"
  schema =
      syntax = "proto3";

      message OtherRecord {
        int32 other_id = 1;
      }
  schema_type = "PROTOBUF"
  service_name = "${service}"
  subject_name = "${ref}.proto"
  version = "1"
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "NONE"
  id = "${project}/${service}"
  project = "${project}"
  service_name = "${service}"
state: data.aiven_kafka_schema.dep
  id = "${project}/${service}/${dep}"
  project = "${project}"
  references.0.name = "${ref}.proto"
  references.0.subject = "${ref}.proto"
  references.0.version = "1"
  schema =
      syntax = "proto3";

      import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
        OtherRecord f2 = 2;
      }
  schema_type = "PROTOBUF"
  service_name = "${service}"
  subject_name = "${dep}"
  version = "1"
```

<details><summary><code>ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}/versions</code></summary>

```json
{
  "references": [
    {
      "name": "${ref}.proto",
      "subject": "${ref}.proto",
      "version": 1
    }
  ],
  "schemaType": "PROTOBUF"
}
```

</details>

## 2. Replace them with AVRO schemas

The AVRO schemas replace the Protobuf ones.

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema_configuration" "foo" {
  project             = "${project}"
  service_name        = "${service}"
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "avro_ref" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${avro_ref}"
  schema_type  = "AVRO"

  schema = <<EOT
    {
      "type": "record",
      "name": "RefRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "id",
          "type": "string"
        }
      ]
    }
  EOT
}

resource "aiven_kafka_schema" "avro_dep" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "${avro_dep}"
  schema_type  = "AVRO"

  references {
    name    = "io.aiven.RefRecord"
    subject = aiven_kafka_schema.avro_ref.subject_name
    version = aiven_kafka_schema.avro_ref.version
  }

  schema = <<EOT
    {
      "type": "record",
      "name": "DepRecord",
      "namespace": "io.aiven",
      "fields": [
        {
          "name": "value",
          "type": "int",
          "default": 0
        },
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
plan: + create aiven_kafka_schema.avro_dep
plan: + create aiven_kafka_schema.avro_ref
plan: - delete aiven_kafka_schema.dep
plan: - delete aiven_kafka_schema.ref
plan: ~ update aiven_kafka_schema_configuration.foo
  compatibility_level: "NONE" -> "BACKWARD"
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}?permanent=true
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}.proto?permanent=false
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}/versions {…}
  schema:
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
                "type": "int",
                "default": 0
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
              }
            ]
          }
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_ref}/versions {"schemaType":"AVRO"}
  schema:
          {
            "type": "record",
            "name": "RefRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "id",
                "type": "string"
              }
            ]
          }
state: aiven_kafka_schema.avro_dep
  id = "${project}/${service}/${avro_dep}"
  project = "${project}"
  references.0.name = "io.aiven.RefRecord"
  references.0.subject = "${avro_ref}"
  references.0.version = "1"
  schema =
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
                "type": "int",
                "default": 0
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
              }
            ]
          }
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${avro_dep}"
  version = "1"
state: aiven_kafka_schema.avro_ref
  id = "${project}/${service}/${avro_ref}"
  project = "${project}"
  schema =
          {
            "type": "record",
            "name": "RefRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "id",
                "type": "string"
              }
            ]
          }
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${avro_ref}"
  version = "1"
state: - aiven_kafka_schema.dep
state: - aiven_kafka_schema.ref
state: aiven_kafka_schema_configuration.foo
- compatibility_level = "NONE"
+ compatibility_level = "BACKWARD"
state: - data.aiven_kafka_schema.dep
```

<details><summary><code>ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}/versions</code></summary>

```json
{
  "references": [
    {
      "name": "io.aiven.RefRecord",
      "subject": "${avro_ref}",
      "version": 1
    }
  ],
  "schemaType": "AVRO"
}
```

</details>

## 3. Add a compatible field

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

 resource "aiven_kafka_schema" "avro_ref" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_ref}"
   schema_type  = "AVRO"

   schema = <<EOT
     {
       "type": "record",
       "name": "RefRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "id",
           "type": "string"
         }
       ]
     }
   EOT
 }

 resource "aiven_kafka_schema" "avro_dep" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_dep}"
   schema_type  = "AVRO"

   references {
     name    = "io.aiven.RefRecord"
     subject = aiven_kafka_schema.avro_ref.subject_name
     version = aiven_kafka_schema.avro_ref.version
   }

   schema = <<EOT
     {
       "type": "record",
       "name": "DepRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "value",
           "type": "int",
           "default": 0
         },
         {
           "name": "ref",
           "type": "io.aiven.RefRecord"
+        },
+        {
+          "name": "note",
+          "type": "string",
+          "default": "ok"
         }
       ]
     }
   EOT
 }
```

```diff output
plan: ~ update aiven_kafka_schema.avro_dep
  schema:
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
                "type": "int",
                "default": 0
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
+             },
+             {
+               "name": "note",
+               "type": "string",
+               "default": "ok"
              }
            ]
          }
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}/versions {…}
  schema:
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
                "type": "int",
                "default": 0
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
              },
              {
                "name": "note",
                "type": "string",
                "default": "ok"
              }
            ]
          }
state: aiven_kafka_schema.avro_dep
  schema =
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
                "type": "int",
                "default": 0
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
+             },
+             {
+               "name": "note",
+               "type": "string",
+               "default": "ok"
              }
            ]
          }
- version = "1"
+ version = "2"
```

<details><summary><code>ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}/versions</code></summary>

```json
{
  "references": [
    {
      "name": "io.aiven.RefRecord",
      "subject": "${avro_ref}",
      "version": 1
    }
  ],
  "schemaType": "AVRO"
}
```

</details>

## 4. Plan an incompatible change

A schema with references skips the plan-time compatibility check, so the plan succeeds.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "avro_ref" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_ref}"
   schema_type  = "AVRO"

   schema = <<EOT
     {
       "type": "record",
       "name": "RefRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "id",
           "type": "string"
         }
       ]
     }
   EOT
 }

 resource "aiven_kafka_schema" "avro_dep" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_dep}"
   schema_type  = "AVRO"

   references {
     name    = "io.aiven.RefRecord"
     subject = aiven_kafka_schema.avro_ref.subject_name
     version = aiven_kafka_schema.avro_ref.version
   }

   schema = <<EOT
     {
       "type": "record",
       "name": "DepRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "value",
-          "type": "int",
+          "type": "string",
-          "default": 0
+          "default": "not-compatible"
         },
         {
           "name": "ref",
           "type": "io.aiven.RefRecord"
-        },
-        {
-          "name": "note",
-          "type": "string",
-          "default": "ok"
         }
       ]
     }
   EOT
 }
```

```diff output
plan: ~ update aiven_kafka_schema.avro_dep
  schema:
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
-               "type": "int",
-               "default": 0
+               "type": "string",
+               "default": "not-compatible"
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
-             },
-             {
-               "name": "note",
-               "type": "string",
-               "default": "ok"
              }
            ]
          }
  version: 2 -> (known after apply)
```

## 5. Apply the incompatible change

The API rejects it on apply.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema_configuration" "foo" {
   project             = "${project}"
   service_name        = "${service}"
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "avro_ref" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_ref}"
   schema_type  = "AVRO"

   schema = <<EOT
     {
       "type": "record",
       "name": "RefRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "id",
           "type": "string"
         }
       ]
     }
   EOT
 }

 resource "aiven_kafka_schema" "avro_dep" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "${avro_dep}"
   schema_type  = "AVRO"

   references {
     name    = "io.aiven.RefRecord"
     subject = aiven_kafka_schema.avro_ref.subject_name
     version = aiven_kafka_schema.avro_ref.version
   }

   schema = <<EOT
     {
       "type": "record",
       "name": "DepRecord",
       "namespace": "io.aiven",
       "fields": [
         {
           "name": "value",
-          "type": "int",
+          "type": "string",
-          "default": 0
+          "default": "not-compatible"
         },
         {
           "name": "ref",
           "type": "io.aiven.RefRecord"
-        },
-        {
-          "name": "note",
-          "type": "string",
-          "default": "ok"
         }
       ]
     }
   EOT
 }
```

```diff output
plan: ~ update aiven_kafka_schema.avro_dep
  schema:
          {
            "type": "record",
            "name": "DepRecord",
            "namespace": "io.aiven",
            "fields": [
              {
                "name": "value",
-               "type": "int",
-               "default": 0
+               "type": "string",
+               "default": "not-compatible"
              },
              {
                "name": "ref",
                "type": "io.aiven.RefRecord"
-             },
-             {
-               "name": "note",
-               "type": "string",
-               "default": "ok"
              }
            ]
          }
  version: 2 -> (known after apply)
error: Incompatible schema, compatibility_mode=BACKWARD. Incompatibilities: reader type: string not compatible with writer type: int
```

## 6. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_dep}?permanent=true
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${avro_ref}?permanent=false
```
