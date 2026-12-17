---
page_title: "aiven_flink_application_deployment Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages the deployment of an Aiven for Apache Flink® application. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_flink_application_deployment (Resource)

Creates and manages the deployment of an Aiven for Apache Flink® application. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_flink_application" "example_app" {
  project      = data.aiven_project.example_project.project
  service_name = "example-flink-service"
  name         = "example-app"
}

resource "aiven_flink_application_version" "main" {
  project        = data.aiven_project.example_project.project
  service_name   = aiven_flink.example_flink.service_name
  application_id = aiven_flink_application.example_app.application_id
  statement      = <<EOT
    INSERT INTO kafka_known_pizza SELECT * FROM kafka_pizza WHERE shop LIKE '%Luigis Pizza%'
  EOT
  sink {
    create_table   = <<EOT
      CREATE TABLE kafka_known_pizza (
        shop STRING,
        name STRING
      ) WITH (
        'connector' = 'kafka',
        'properties.bootstrap.servers' = '',
        'scan.startup.mode' = 'earliest-offset',
        'topic' = 'sink_topic',
        'value.format' = 'json'
      )
    EOT
    integration_id = aiven_service_integration.flink_to_kafka.integration_id
  }
  source {
    create_table   = <<EOT
      CREATE TABLE kafka_pizza (
        shop STRING,
        name STRING
      ) WITH (
        'connector' = 'kafka',
        'properties.bootstrap.servers' = '',
        'scan.startup.mode' = 'earliest-offset',
        'topic' = 'source_topic',
        'value.format' = 'json'
      )
    EOT
    integration_id = aiven_service_integration.flink_to_kafka.integration_id
  }
}

resource "aiven_flink_application_deployment" "main" {
  project        = data.aiven_project.example_project.project
  service_name   = aiven_flink.example_flink.service_name
  application_id = aiven_flink_application.example_app.application_id
  version_id     = aiven_flink_application_version.main.application_version_id
}
```

## Schema

### Required

- `application_id` (String) Application Id. Must be a valid UUID. Changing this property forces recreation of the resource.
- `project` (String) Project name. Changing this property forces recreation of the resource.
- `service_name` (String) Service name. Changing this property forces recreation of the resource.
- `version_id` (String) ApplicationVersion ID. Must be a valid UUID. Changing this property forces recreation of the resource.

### Optional

- `parallelism` (Number) Reading of Flink parallel execution documentation is recommended before setting this value to other than 1. Please do not set this value higher than (total number of nodes x `number_of_task_slots`), or every new job created will fail. Value must be between `1` and `128`. The default value is `1`. Changing this property forces recreation of the resource.
- `restart_enabled` (Boolean) Specifies whether a Flink Job is restarted in case it fails. The default value is `true`. Changing this property forces recreation of the resource.
- `starting_savepoint` (String) Job savepoint. Length must be between `1` and `2048`. Changing this property forces recreation of the resource.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `created_at` (String) The creation timestamp of this entity in ISO 8601 format, always in UTC.
- `created_by` (String) The creator of this entity.
- `deployment_id` (String) Deployment ID.
- `id` (String) Resource ID composed as: `project/service_name/application_id/deployment_id`.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `default` (String, Deprecated) Timeout for all operations. Deprecated, use operation-specific timeouts instead.
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_flink_application_deployment.example PROJECT/SERVICE_NAME/APPLICATION_ID/DEPLOYMENT_ID
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_flink_application_deployment.example
  identity = {
    project        = "PROJECT"
    service_name   = "SERVICE_NAME"
    application_id = "APPLICATION_ID"
    deployment_id  = "DEPLOYMENT_ID"
  }
}
```
