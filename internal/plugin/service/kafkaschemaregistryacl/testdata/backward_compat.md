# `aiven_kafka_schema_registry_acl`: backward compatibility

State from the last SDKv2 release keeps working.

1. [Create an ACL with the last SDKv2 release](#1-create-an-acl-with-the-last-sdkv2-release)
2. [Apply with the current provider](#2-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create an ACL with the last SDKv2 release

```console
$ terraform apply -provider=4.47.0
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
```

```diff output
plan: + create aiven_kafka_schema_registry_acl.foo
plan: + create aiven_kafka_topic.foo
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
```

## 2. Apply with the current provider

The current provider reads the old state with no changes.

```console
$ terraform apply
```

```diff output
plan: no changes
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceKafkaTopicDelete DELETE /v1/project/${project}/service/${service}/topic/${topic}
api: ServiceSchemaRegistryAclDelete DELETE /v1/project/${project}/service/${service}/kafka/schema-registry/acl/<masked-1>
```
