# `aiven_kafka_schema`: replacement invalid json

A replacement checks the new schema at plan time, before it deletes anything. A reference in an
older version makes the source's deletion permanent, so a failed replacement would lose it. No plan
below writes to the API.

1. [Create a schema with a reference](#1-create-a-schema-with-a-reference)
2. [Drop the reference](#2-drop-the-reference)
3. [Plan a replacement with invalid JSON](#3-plan-a-replacement-with-invalid-json)
4. [Plan a replacement with an unknown subject](#4-plan-a-replacement-with-an-unknown-subject)
5. [Plan a replacement with an unknown schema](#5-plan-a-replacement-with-an-unknown-schema)
6. [Plan a replacement with an empty schema](#6-plan-a-replacement-with-an-empty-schema)
7. [Plan the last config again](#7-plan-the-last-config-again)
8. [Destroy](#8-destroy)

## 1. Create a schema with a reference

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema" "ref" {
  project      = "${project}"
  service_name = "${service}"
  subject_name = "${ref}"
  schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
}

resource "aiven_kafka_schema" "source" {
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${source}"
  compatibility_level = "NONE"
  depends_on          = [aiven_kafka_schema.ref]
  references {
    name    = "Ref"
    subject = aiven_kafka_schema.ref.subject_name
    version = aiven_kafka_schema.ref.version
  }
  schema = "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}"
}
```

```diff output
plan: + create aiven_kafka_schema.ref
plan: + create aiven_kafka_schema.source
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}/versions {"schema":"{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions {…}
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${source} {"compatibility":"NONE"}
state: aiven_kafka_schema.ref
  id = "${project}/${service}/${ref}"
  project = "${project}"
  schema = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${ref}"
  version = "1"
state: aiven_kafka_schema.source
  compatibility_level = "NONE"
  id = "${project}/${service}/${source}"
  project = "${project}"
  references.0.name = "Ref"
  references.0.subject = "${ref}"
  references.0.version = "1"
  schema = "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${source}"
  version = "1"
```

<details><summary><code>ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions</code></summary>

```json
{
  "references": [
    {
      "name": "Ref",
      "subject": "${ref}",
      "version": 1
    }
  ],
  "schema": "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}"
}
```

</details>

## 2. Drop the reference

The source drops its reference in version 2.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
+  schema              = "{\"type\":\"string\"}"
-  references {
-    name    = "Ref"
-    subject = aiven_kafka_schema.ref.subject_name
-    version = aiven_kafka_schema.ref.version
-  }
-  schema = "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}"
 }
```

```diff output
plan: ~ update aiven_kafka_schema.source
  references[0].name: "Ref" -> null
  references[0].subject: "${ref}" -> null
  references[0].version: 1 -> null
  schema: "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}" -> "{\"type\":\"string\"}"
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions {"schema":"{\"type\":\"string\"}","schemaType":"AVRO"}
state: aiven_kafka_schema.source
- references.0.name = "Ref"
- references.0.subject = "${ref}"
- references.0.version = "1"
- schema = "{\"type\":\"record\",\"name\":\"Original\",\"fields\":[{\"name\":\"ref\",\"type\":\"Ref\"}]}"
+ schema = "{\"type\":\"string\"}"
- version = "1"
+ version = "2"
```

## 3. Plan a replacement with invalid JSON

An invalid JSON schema fails the plan of the replacement.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
+  schema_type         = "JSON"
-  schema              = "{\"type\":\"string\"}"
+  schema              = "{\"type\":\"strng\"}"
 }
```

```diff output
error: unable to check schema validity
```

## 4. Plan a replacement with an unknown subject

Unknown inputs leave the check to the API on apply.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
-  subject_name        = "${source}"
+  subject_name        = terraform_data.input.output
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
+  schema_type         = "JSON"
-  schema              = "{\"type\":\"string\"}"
+  schema              = "{\"type\":\"strng\"}"
 }
+
+resource "terraform_data" "input" {
+  input = "resolved-at-apply"
+}
```

```diff output
plan: -/+ replace aiven_kafka_schema.source
  id: "${project}/${service}/${source}" -> (known after apply)
  schema: "{\"type\":\"string\"}" -> "{\"type\":\"strng\"}"
  schema_type: "AVRO" -> "JSON" (forces replacement)
  subject_name: "${source}" -> (known after apply) (forces replacement)
  version: 2 -> (known after apply)
plan: + create terraform_data.input
```

## 5. Plan a replacement with an unknown schema

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
-  schema              = "{\"type\":\"string\"}"
+  schema_type         = "JSON"
+  schema              = terraform_data.input.output
 }
+
+resource "terraform_data" "input" {
+  input = "resolved-at-apply"
+}
```

```diff output
plan: -/+ replace aiven_kafka_schema.source
  id: "${project}/${service}/${source}" -> (known after apply)
  schema: "{\"type\":\"string\"}" -> (known after apply)
  schema_type: "AVRO" -> "JSON" (forces replacement)
  version: 2 -> (known after apply)
plan: + create terraform_data.input
```

## 6. Plan a replacement with an empty schema

An empty schema fails too.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
-  subject_name        = "${source}"
+  subject_name        = "${source}-renamed"
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
-  schema              = "{\"type\":\"string\"}"
+  schema              = ""
 }
```

```diff output
error: schema validation error
```

## 7. Plan the last config again

Versions 1 and 2 are still there: the plan has no changes.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "ref" {
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${ref}"
   schema       = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "NONE"
   depends_on          = [aiven_kafka_schema.ref]
   schema              = "{\"type\":\"string\"}"
 }
```

```diff output
plan: no changes
```

## 8. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}?permanent=true
```
