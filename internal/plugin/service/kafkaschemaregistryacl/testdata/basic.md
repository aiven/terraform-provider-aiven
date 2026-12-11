# `aiven_kafka_schema_registry_acl`: basic

A registry ACL for a topic's subject, read back by its ID and by its fields, then imported.

Record the outputs with:

```sh
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkaschemaregistryacl task test-acc -- -run TestAccAivenKafkaSchemaRegistryACL
```

1. [Create an ACL and read it back](#1-create-an-acl-and-read-it-back)
2. [Import it](#2-import-it)
3. [Destroy](#3-destroy)

## 1. Create an ACL and read it back

```console
$ terraform apply
```

```hcl
resource "aiven_kafka_topic" "foo" {
  project      = "${project}"
  service_name = "${service}"
  topic_name   = "${topic}"
  partitions   = 3
  replication  = 2
}

resource "aiven_kafka_schema_registry_acl" "foo" {
  project      = "${project}"
  service_name = "${service}"
  resource     = "Subject:${aiven_kafka_topic.foo.topic_name}"
  username     = "${user}"
  permission   = "schema_registry_read"
}

data "aiven_kafka_schema_registry_acl" "by_id" {
  project      = aiven_kafka_schema_registry_acl.foo.project
  service_name = aiven_kafka_schema_registry_acl.foo.service_name
  acl_id       = aiven_kafka_schema_registry_acl.foo.acl_id
}

data "aiven_kafka_schema_registry_acl" "by_fields" {
  project      = aiven_kafka_schema_registry_acl.foo.project
  service_name = aiven_kafka_schema_registry_acl.foo.service_name
  permission   = aiven_kafka_schema_registry_acl.foo.permission
  resource     = aiven_kafka_schema_registry_acl.foo.resource
  username     = aiven_kafka_schema_registry_acl.foo.username
}
```

```diff output
plan: <= read data.aiven_kafka_schema_registry_acl.by_fields
plan: <= read data.aiven_kafka_schema_registry_acl.by_id
plan: + create aiven_kafka_schema_registry_acl.foo
plan: + create aiven_kafka_topic.foo
api: ServiceKafkaTopicCreate /v1/project/${project}/service/${service}/topic {"partitions":3,"replication":2,"topic_name":"${topic}"}
api: ServiceSchemaRegistryAclAdd /v1/project/${project}/service/${service}/kafka/schema-registry/acl {"permission":"schema_registry_read","resource":"Subject:${topic}","username":"${user}"}
state: aiven_kafka_schema_registry_acl.foo
  acl_id = <masked-1>
  id = "${project}/${service}/<masked-1>"
  permission = "schema_registry_read"
  project = "${project}"
  resource = "Subject:${topic}"
  service_name = "${service}"
  username = "${user}"
state: aiven_kafka_topic.foo
  id = "${project}/${service}/${topic}"
  partitions = "3"
  project = "${project}"
  replication = "2"
  service_name = "${service}"
  termination_protection = "false"
  topic_name = "${topic}"
state: data.aiven_kafka_schema_registry_acl.by_fields
  acl_id = <masked-1>
  id = "${project}/${service}/<masked-1>"
  permission = "schema_registry_read"
  project = "${project}"
  resource = "Subject:${topic}"
  service_name = "${service}"
  username = "${user}"
state: data.aiven_kafka_schema_registry_acl.by_id
  acl_id = <masked-1>
  id = "${project}/${service}/<masked-1>"
  permission = "schema_registry_read"
  project = "${project}"
  resource = "Subject:${topic}"
  service_name = "${service}"
  username = "${user}"
```

## 2. Import it

```console
$ terraform import aiven_kafka_schema_registry_acl.foo
```

```diff output
import: aiven_kafka_schema_registry_acl ${project}/${service}/<masked-1>
  acl_id = <masked-1>
  id = "${project}/${service}/<masked-1>"
  permission = "schema_registry_read"
  project = "${project}"
  resource = "Subject:${topic}"
  service_name = "${service}"
  username = "${user}"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete /v1/project/${project}/service/${service}/topic/${topic}
api: ServiceSchemaRegistryAclDelete /v1/project/${project}/service/${service}/kafka/schema-registry/acl/<masked-1>
```
