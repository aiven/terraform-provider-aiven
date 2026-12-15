# `aiven_kafka_schema`: historical references

A subject a past version referenced can still be destroyed. The subject-level policy keeps the
global one as it is.

1. [Create a schema with a reference](#1-create-a-schema-with-a-reference)
2. [Drop the reference](#2-drop-the-reference)
3. [Destroy](#3-destroy)

## 1. Create a schema with a reference

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema" "ref" {
  project      = "${project}"
  service_name = "${service}"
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
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${dep}"
  schema_type         = "PROTOBUF"
  compatibility_level = "NONE"

  references {
    name    = aiven_kafka_schema.ref.subject_name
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
```

```diff output
plan: + create aiven_kafka_schema.dep
plan: + create aiven_kafka_schema.ref
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}/versions {…}
  schema:
      syntax = "proto3";
      import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
        OtherRecord f2 = 2;
      }
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${dep} {"compatibility":"NONE"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}.proto/versions {"schemaType":"PROTOBUF"}
  schema:
      syntax = "proto3";

      message OtherRecord {
        int32 other_id = 1;
      }
state: aiven_kafka_schema.dep
  compatibility_level = "NONE"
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

## 2. Drop the reference

Version 2 drops the reference, version 1 keeps it.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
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
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${dep}"
   schema_type         = "PROTOBUF"
   compatibility_level = "NONE"

+  depends_on = [aiven_kafka_schema.ref]
-  references {
-    name    = aiven_kafka_schema.ref.subject_name
-    subject = aiven_kafka_schema.ref.subject_name
-    version = aiven_kafka_schema.ref.version
-  }

   schema = <<EOT
 syntax = "proto3";
-import "${ref}.proto";

 message MyRecord {
   string f1 = 1;
-  OtherRecord f2 = 2;
+  string f2 = 2;
 }
 EOT
 }
```

```diff output
plan: ~ update aiven_kafka_schema.dep
  references[0].name: "${ref}.proto" -> null
  references[0].subject: "${ref}.proto" -> null
  references[0].version: 1 -> null
  schema:
      syntax = "proto3";
-     import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
-       OtherRecord f2 = 2;
+       string f2 = 2;
      }
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}/versions {"schemaType":"PROTOBUF"}
  schema:
      syntax = "proto3";

      message MyRecord {
        string f1 = 1;
        string f2 = 2;
      }
state: aiven_kafka_schema.dep
- references.0.name = "${ref}.proto"
- references.0.subject = "${ref}.proto"
- references.0.version = "1"
  schema =
      syntax = "proto3";
-     import "${ref}.proto";

      message MyRecord {
        string f1 = 1;
-       OtherRecord f2 = 2;
+       string f2 = 2;
      }
- version = "1"
+ version = "2"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${dep}?permanent=true
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}.proto?permanent=false
```
