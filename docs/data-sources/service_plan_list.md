---
page_title: "aiven_service_plan_list Data Source - terraform-provider-aiven"
subcategory: ""
description: |-
  A list of service plans for a given project and service type.
---

# aiven_service_plan_list (Data Source)

A list of service plans for a given project and service type.

## Example Usage

```terraform
# Use the `aiven_plans` data source to query available service plans and their cloud availability.

data "aiven_service_plan_list" "kafka_plans" {
  project      = "example-project-name"
  service_type = "kafka"
}

# List all available plan names
output "plan_names" {
  value = [for plan in data.aiven_service_plan_list.kafka_plans.service_plans : plan.service_plan]
}

# Find a specific plan
locals {
  business_plan = one([
    for plan in data.aiven_service_plan_list.kafka_plans.service_plans :
      plan if plan.service_plan == "business-4"
  ])
}

# All available region names (cloud names) for the "business-4" plan
output "business_4_region_names" {
  value = keys(local.business_plan.regions)
}

# CPU count for the "business-4" plan in "aws-eu-west-1"
output "business_4_aws_eu_west_1_cpu" {
  value = local.business_plan.regions["aws-eu-west-1"].node_cpu_count
}

# Memory amount for the "business-4" plan in "aws-eu-west-1"
output "business_4_aws_eu_west_1_memory" {
  value = local.business_plan.regions["aws-eu-west-1"].node_memory_mb
}
```

## Schema

### Required

- `project` (String) Project name.
- `service_type` (String) Service type.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `id` (String) Resource ID composed as: `project/service_type`.
- `service_plans` (Block List) List of plans available for this type of service (see [below for nested schema](#nestedblock--service_plans))

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).


<a id="nestedblock--service_plans"></a>
### Nested Schema for `service_plans`

Read-Only:

- `is_cluster_plan` (Boolean) True when the plan is a cluster plan with dedicated node groups.
- `managed_cluster_plan` (Boolean) True when the plan's topology is set via user config and its region price is per node.
- `max_memory_percent` (Number) Maximum amount of system memory as a percentage (0-100) the service can actually use after taking into account management overhead. This is relevant for memory bound services for which some service management operations require allocating proportional amount of memory on top the basic load.
- `node_count` (Number) Number of nodes in this service plan.
- `primary_count` (Number) Number of primary nodes in this Valkey cluster service plan.
- `regions` (Attributes Map) Service plan hourly price per cloud region (see [below for nested schema](#nestedatt--service_plans--regions))
- `service_plan` (String) Subscription plan.
- `service_type` (String) Service type code.
- `shard_count` (Number) Number of shards in this service plan.
- `state` (String) State of the plan. Services on a deprecated plan can be updated and changed to other plans, but new services can't be created on it and services can't be changed to it, unless the project is exempted. The possible values are `active` and `deprecated`.

<a id="nestedatt--service_plans--regions"></a>
### Nested Schema for `service_plans.regions`

Read-Only:

- `disk_space_cap_mb` (Number) Maximum amount of disk space possible for the plan in the given region.
- `disk_space_gb_price_usd` (String) Hourly additional disk space price per GiB in this region.
- `disk_space_mb` (Number) Combined amount of service disk space of all service nodes in megabytes.
- `disk_space_step_mb` (Number) Disk space change step size.
- `node_cpu_count` (Number) Number of CPU cores on each service node.
- `node_memory_mb` (Number) Amount of memory on each service node in megabytes.
- `object_storage_gb_price_usd` (String) Hourly object storage price per GiB in this region.
- `price_usd` (String) Hourly service price in this region.
