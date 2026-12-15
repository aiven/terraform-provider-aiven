# `aiven_kafka_schema`: lifecycle

Schemas on a service whose registry is turned off and on. The service's state holds secrets, so it
prints its address only.

1. [Create a service with a schema](#1-create-a-service-with-a-schema)
2. [Turn the registry off](#2-turn-the-registry-off)
3. [Turn the registry on](#3-turn-the-registry-on)
4. [Turn the registry off and remove the schema](#4-turn-the-registry-off-and-remove-the-schema)
5. [Turn the registry on](#5-turn-the-registry-on)
6. [Add the schema back](#6-add-the-schema-back)
7. [Destroy](#7-destroy)

## 1. Create a service with a schema

```console
$ terraform apply
```

```hcl
resource "aiven_kafka" "bar" {
  project                 = "${project}"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = "${kafka}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  kafka_user_config {
    schema_registry = true

    kafka {
      group_max_session_timeout_ms = 70000
      log_retention_bytes          = 1000000000
    }
  }
}

resource "aiven_kafka_schema_configuration" "foo" {
  project             = aiven_kafka.bar.project
  service_name        = aiven_kafka.bar.service_name
  compatibility_level = "BACKWARD"
}

resource "aiven_kafka_schema" "foo" {
  project      = aiven_kafka_schema_configuration.foo.project
  service_name = aiven_kafka_schema_configuration.foo.service_name
  subject_name = "kafka-schema-lifecycle"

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
plan: + create aiven_kafka.bar
plan: + create aiven_kafka_schema.foo
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${kafka}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${kafka}/kafka/schema/subjects/kafka-schema-lifecycle/versions {}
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
state: aiven_kafka.bar
state: aiven_kafka_schema.foo
  id = "${project}/${kafka}/kafka-schema-lifecycle"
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
  service_name = "${kafka}"
  subject_name = "kafka-schema-lifecycle"
  version = "1"
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${kafka}"
  project = "${project}"
  service_name = "${kafka}"
```

## 2. Turn the registry off

With the registry off, the refresh drops the unreadable schema, so the next plan creates it.

```console
$ terraform apply -expect-changes
```

```diff
 resource "aiven_kafka" "bar" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${kafka}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   kafka_user_config {
-    schema_registry = true
+    schema_registry = false

     kafka {
       group_max_session_timeout_ms = 70000
       log_retention_bytes          = 1000000000
     }
   }
 }

 resource "aiven_kafka_schema_configuration" "foo" {
   project             = aiven_kafka.bar.project
   service_name        = aiven_kafka.bar.service_name
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "foo" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "kafka-schema-lifecycle"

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
plan: ~ update aiven_kafka.bar
```

## 3. Turn the registry on

With the registry back on, the schema is created again.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka" "bar" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${kafka}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   kafka_user_config {
-    schema_registry = false
+    schema_registry = true

     kafka {
       group_max_session_timeout_ms = 70000
       log_retention_bytes          = 1000000000
     }
   }
 }

 resource "aiven_kafka_schema_configuration" "foo" {
   project             = aiven_kafka.bar.project
   service_name        = aiven_kafka.bar.service_name
   compatibility_level = "BACKWARD"
 }

 resource "aiven_kafka_schema" "foo" {
   project      = aiven_kafka_schema_configuration.foo.project
   service_name = aiven_kafka_schema_configuration.foo.service_name
   subject_name = "kafka-schema-lifecycle"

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
plan: ~ update aiven_kafka.bar
plan: + create aiven_kafka_schema.foo
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${kafka}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${kafka}/kafka/schema/subjects/kafka-schema-lifecycle/versions {}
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
```

## 4. Turn the registry off and remove the schema

Turning the registry off and removing the schema together still deletes its subject.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka" "bar" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${kafka}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   kafka_user_config {
-    schema_registry = true
+    schema_registry = false

     kafka {
       group_max_session_timeout_ms = 70000
       log_retention_bytes          = 1000000000
     }
   }
 }
-
-resource "aiven_kafka_schema_configuration" "foo" {
-  project             = aiven_kafka.bar.project
-  service_name        = aiven_kafka.bar.service_name
-  compatibility_level = "BACKWARD"
-}
-
-resource "aiven_kafka_schema" "foo" {
-  project      = aiven_kafka_schema_configuration.foo.project
-  service_name = aiven_kafka_schema_configuration.foo.service_name
-  subject_name = "kafka-schema-lifecycle"
-
-  schema = <<EOT
-    {
-      "doc": "example",
-      "fields": [
-        {
-          "default": 5,
-          "doc": "my test number",
-          "name": "test",
-          "namespace": "test",
-          "type": "int"
-        }
-      ],
-      "name": "example",
-      "namespace": "example",
-      "type": "record"
-    }
-  EOT
-}
```

```diff output
plan: ~ update aiven_kafka.bar
plan: - delete aiven_kafka_schema.foo
plan: - delete aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${kafka}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${kafka}/kafka/schema/subjects/kafka-schema-lifecycle?permanent=false
state: - aiven_kafka_schema.foo
state: - aiven_kafka_schema_configuration.foo
```

## 5. Turn the registry on

```console
$ terraform apply
```

```diff
 resource "aiven_kafka" "bar" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${kafka}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   kafka_user_config {
-    schema_registry = false
+    schema_registry = true

     kafka {
       group_max_session_timeout_ms = 70000
       log_retention_bytes          = 1000000000
     }
   }
 }
```

```diff output
plan: ~ update aiven_kafka.bar
```

## 6. Add the schema back

The registry keeps the history, so the schema comes back as version 2.

```console
$ terraform apply
```

```diff
 resource "aiven_kafka" "bar" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${kafka}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   kafka_user_config {
     schema_registry = true

     kafka {
       group_max_session_timeout_ms = 70000
       log_retention_bytes          = 1000000000
     }
   }
 }
+
+resource "aiven_kafka_schema_configuration" "foo" {
+  project             = aiven_kafka.bar.project
+  service_name        = aiven_kafka.bar.service_name
+  compatibility_level = "BACKWARD"
+}
+
+resource "aiven_kafka_schema" "foo" {
+  project      = aiven_kafka_schema_configuration.foo.project
+  service_name = aiven_kafka_schema_configuration.foo.service_name
+  subject_name = "kafka-schema-lifecycle"
+
+  schema = <<EOT
+    {
+      "doc": "example",
+      "fields": [
+        {
+          "default": 5,
+          "doc": "my test number",
+          "name": "test",
+          "namespace": "test",
+          "type": "int"
+        }
+      ],
+      "name": "example",
+      "namespace": "example",
+      "type": "record"
+    }
+  EOT
+}
```

```diff output
plan: + create aiven_kafka_schema.foo
plan: + create aiven_kafka_schema_configuration.foo
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${kafka}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectVersionPost POST /v1/project/${project}/service/${kafka}/kafka/schema/subjects/kafka-schema-lifecycle/versions {}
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
  id = "${project}/${kafka}/kafka-schema-lifecycle"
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
  service_name = "${kafka}"
  subject_name = "kafka-schema-lifecycle"
  version = "2"
state: aiven_kafka_schema_configuration.foo
  compatibility_level = "BACKWARD"
  id = "${project}/${kafka}"
  project = "${project}"
  service_name = "${kafka}"
```

## 7. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceSchemaRegistryGlobalConfigPut PUT /v1/project/${project}/service/${kafka}/kafka/schema/config {"compatibility":"BACKWARD"}
api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/${project}/service/${kafka}/kafka/schema/subjects/kafka-schema-lifecycle?permanent=false
```
