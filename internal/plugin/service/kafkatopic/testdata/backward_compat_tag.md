# `aiven_kafka_topic`: backward compatibility of tags

A tag with no value, which the SDKv2 schema allowed, still plans with the current provider.

1. [Plan with the last SDKv2 release](#1-plan-with-the-last-sdkv2-release)
2. [Plan with the current provider](#2-plan-with-the-current-provider)

## 1. Plan with the last SDKv2 release

```console
$ terraform plan -provider=4.56.0
```

```hcl
resource "aiven_kafka_topic" "tag" {
  project                = "${project}"
  service_name           = "${service}"
  topic_name             = "${tag}"
  partitions             = 3
  replication            = 2
  termination_protection = false

  tag {
    key = "environment"
  }
}
```

```diff output
plan: + create aiven_kafka_topic.tag
```

## 2. Plan with the current provider

```console
$ terraform plan
```

```diff output
plan: + create aiven_kafka_topic.tag
```
