# `aiven_kafka_schema`: replacement occupied subject

A replacement into a subject that holds an incompatible schema fails at plan time, and leaves both
subjects as they were.

1. [Create two schemas](#1-create-two-schemas)
2. [Plan a new type](#2-plan-a-new-type)
3. [Plan a move into the other subject](#3-plan-a-move-into-the-other-subject)
4. [Plan the last config again](#4-plan-the-last-config-again)
5. [Move into a free subject](#5-move-into-a-free-subject)
6. [Destroy](#6-destroy)

## 1. Create two schemas

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_schema" "target" {
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${target}"
  compatibility_level = "BACKWARD"
  schema              = "{\"type\":\"int\"}"
}

resource "aiven_kafka_schema" "source" {
  project             = "${project}"
  service_name        = "${service}"
  subject_name        = "${source}"
  compatibility_level = "BACKWARD"
  schema              = "{\"type\":\"string\"}"
}
```

```diff output
plan: + create aiven_kafka_schema.source
plan: + create aiven_kafka_schema.target
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}/versions {"schema":"{\"type\":\"string\"}"}
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${source} {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${target}/versions {"schema":"{\"type\":\"int\"}"}
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${target} {"compatibility":"BACKWARD"}
state: aiven_kafka_schema.source
  compatibility_level = "BACKWARD"
  id = "${project}/${service}/${source}"
  project = "${project}"
  schema = "{\"type\":\"string\"}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${source}"
  version = "1"
state: aiven_kafka_schema.target
  compatibility_level = "BACKWARD"
  id = "${project}/${service}/${target}"
  project = "${project}"
  schema = "{\"type\":\"int\"}"
  schema_type = "AVRO"
  service_name = "${service}"
  subject_name = "${target}"
  version = "1"
```

## 2. Plan a new type

A new type is a replacement, checked against the subject.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "target" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${target}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"int\"}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "BACKWARD"
+  schema_type         = "JSON"
-  schema              = "{\"type\":\"string\"}"
+  schema              = "{\"type\":\"object\"}"
 }
```

```diff output
error: subject "${source}": schema is not compatible with previous version
```

## 3. Plan a move into the other subject

Moving the source into the target's subject is incompatible with the target's schema.

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "target" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${target}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"int\"}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
-  subject_name        = "${source}"
+  subject_name        = "${target}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"string\"}"
 }
```

```diff output
error: subject "${target}": schema is not compatible with previous version
```

## 4. Plan the last config again

```console
$ terraform plan
```

```diff
 resource "aiven_kafka_schema" "target" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${target}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"int\"}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${source}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"string\"}"
 }
```

```diff output
plan: no changes
```

## 5. Move into a free subject

A free subject takes the replacement.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka_schema" "target" {
   project             = "${project}"
   service_name        = "${service}"
   subject_name        = "${target}"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"int\"}"
 }

 resource "aiven_kafka_schema" "source" {
   project             = "${project}"
   service_name        = "${service}"
-  subject_name        = "${source}"
+  subject_name        = "${source}-free"
   compatibility_level = "BACKWARD"
   schema              = "{\"type\":\"string\"}"
 }
```

```diff output
plan: -/+ replace aiven_kafka_schema.source
  id: "${project}/${service}/${source}" -> (known after apply)
  schema_type: "AVRO" -> (known after apply)
  subject_name: "${source}" -> "${source}-free" (forces replacement)
  version: 1 -> (known after apply)
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}?permanent=false
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}-free/versions {"schema":"{\"type\":\"string\"}"}
api: ServiceSchemaRegistrySubjectConfigPut PUT /v1/project/${project}/service/${service}/kafka/schema/config/${source}-free {"compatibility":"BACKWARD"}
state: aiven_kafka_schema.source
- id = "${project}/${service}/${source}"
+ id = "${project}/${service}/${source}-free"
- subject_name = "${source}"
+ subject_name = "${source}-free"
```

## 6. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${source}-free?permanent=false
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${service}/kafka/schema/subjects/${target}?permanent=false
```
