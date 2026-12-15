# `aiven_kafka_schema`: first dynamic reference

A first reference whose subject is unknown at plan time registers a new version.

1. [Create a schema without references](#1-create-a-schema-without-references)
2. [Add a reference unknown at plan time](#2-add-a-reference-unknown-at-plan-time)
3. [Destroy](#3-destroy)

## 1. Create a schema without references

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
  project      = "${project}"
  service_name = "${service}"
  subject_name = "${source}"
  schema       = "{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}"
}
```

```diff output
plan: + create aiven_kafka_schema.ref
plan: + create aiven_kafka_schema.source
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}/versions {"schema":"{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions {"schema":"{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}"}
state: aiven_kafka_schema.ref
  id = "${project}/${service}/${ref}"
  project = "${project}"
  schema = "{\"type\":\"record\",\"name\":\"Ref\",\"fields\":[]}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${ref}"
  version = "1"
state: aiven_kafka_schema.source
  id = "${project}/${service}/${source}"
  project = "${project}"
  schema = "{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${source}"
  version = "1"
```

## 2. Add a reference unknown at plan time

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
   project      = "${project}"
   service_name = "${service}"
   subject_name = "${source}"
+  dynamic "references" {
+    for_each = toset(terraform_data.names.output)
+    content {
+      name    = "Ref"
+      subject = references.value
+      version = aiven_kafka_schema.ref.version
+    }
+  }
-  schema       = "{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}"
+  schema = "{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}"
 }
+
+resource "terraform_data" "names" {
+  input = [aiven_kafka_schema.ref.subject_name]
+}
```

```diff output
plan: ~ update aiven_kafka_schema.source
  version: 1 -> (known after apply)
plan: + create terraform_data.names
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions {…}
state: aiven_kafka_schema.source
+ references.0.name = "Ref"
+ references.0.subject = "${ref}"
+ references.0.version = "1"
- version = "1"
+ version = "2"
state: terraform_data.names
  id = <set>
  input.0 = "${ref}"
  output.0 = "${ref}"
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
  "schema": "{\"type\":\"record\",\"name\":\"Order\",\"fields\":[]}",
  "schemaType": "AVRO"
}
```

</details>

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${ref}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}?permanent=true
```
