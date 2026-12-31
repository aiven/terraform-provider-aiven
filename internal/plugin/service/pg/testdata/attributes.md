# `aiven_pg`: attributes, a new state and an import

Attributes outside the user config: a change of the timeouts, a value unknown until apply and a
change outside Terraform. Then the service leaves the state and comes back with an `import` block.
Finally, set `cmk_id` on the imported service.
The ids in the titles are the rows of `internal/protocore/PLAN.md`.

1. [Create](#1-create)
2. [R7: change only the timeouts](#2-r7-change-only-the-timeouts)
3. [R8: a computed attribute unknown until apply](#3-r8-a-computed-attribute-unknown-until-apply)
4. [R1: change an attribute](#4-r1-change-an-attribute)
5. [Change the maintenance window behind Terraform's back](#5-change-the-maintenance-window-behind-terraforms-back)
6. [R11: restore the maintenance window](#6-r11-restore-the-maintenance-window)
7. [Forget the service](#7-forget-the-service)
8. [C2: import the service with a user config](#8-c2-import-the-service-with-a-user-config)
9. [Set `cmk_id` to the zero UUID](#9-set-cmk_id-to-the-zero-uuid)
10. [Destroy](#10-destroy)

## 1. Create

```console
$ terraform apply
```

```hcl
resource "aiven_pg" "foo" {
  project                 = "${project}"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-4"
  service_name            = "${pg}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  pg_user_config {
    work_mem = 4
  }
}

data "aiven_pg" "foo" {
  project      = aiven_pg.foo.project
  service_name = aiven_pg.foo.service_name
}
```

```diff output
plan: <= read data.aiven_pg.foo
plan: + create aiven_pg.foo
api: ServiceCreate POST /v1/project/${project}/service {…}
state: aiven_pg.foo
  cloud_name = "google-europe-west1"
  components.0.component = "pg"
  components.0.connection_uri = "<masked-1>:<masked-2>"
  components.0.host = <masked-1>
  components.0.port = <masked-2>
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "pgbouncer"
  components.1.connection_uri = "<masked-1>:<masked-3>"
  components.1.host = <masked-1>
  components.1.port = <masked-3>
  components.1.route = "dynamic"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "400GiB"
  disk_space_default = "80GiB"
  disk_space_step = "10GiB"
  disk_space_used = "80GiB"
  id = "${project}/${pg}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  pg.0.dbname = <sensitive>
  pg.0.host = <sensitive>
  pg.0.max_connections = <sensitive>
  pg.0.params.0.database_name = <sensitive>
  pg.0.params.0.host = <sensitive>
  pg.0.params.0.password = <sensitive>
  pg.0.params.0.port = <sensitive>
  pg.0.params.0.sslmode = <sensitive>
  pg.0.params.0.user = <sensitive>
  pg.0.password = <sensitive>
  pg.0.port = <sensitive>
  pg.0.sslmode = <sensitive>
  pg.0.uri = <sensitive>
  pg.0.uris.0 = <sensitive>
  pg.0.user = <sensitive>
  pg_user_config.0.work_mem = "4"
  plan = "startup-4"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${pg}"
  service_password = <sensitive>
  service_port = <masked-2>
  service_type = "pg"
  service_uri = <sensitive>
  service_username = "<sensitive>"
  state = <set>
  termination_protection = "false"
state: data.aiven_pg.foo
  cloud_name = "google-europe-west1"
  components.0.component = "pg"
  components.0.connection_uri = "<masked-1>:<masked-2>"
  components.0.host = <masked-1>
  components.0.port = <masked-2>
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "pgbouncer"
  components.1.connection_uri = "<masked-1>:<masked-3>"
  components.1.host = <masked-1>
  components.1.port = <masked-3>
  components.1.route = "dynamic"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "400GiB"
  disk_space_default = "80GiB"
  disk_space_step = "10GiB"
  disk_space_used = "80GiB"
  id = "${project}/${pg}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  pg.0.dbname = <sensitive>
  pg.0.host = <sensitive>
  pg.0.max_connections = <sensitive>
  pg.0.params.0.database_name = <sensitive>
  pg.0.params.0.host = <sensitive>
  pg.0.params.0.password = <sensitive>
  pg.0.params.0.port = <sensitive>
  pg.0.params.0.sslmode = <sensitive>
  pg.0.params.0.user = <sensitive>
  pg.0.password = <sensitive>
  pg.0.port = <sensitive>
  pg.0.sslmode = <sensitive>
  pg.0.uri = <sensitive>
  pg.0.uris.0 = <sensitive>
  pg.0.user = <sensitive>
  pg_user_config.0.backup_hour = <set>
  pg_user_config.0.backup_interval_hours = "0"
  pg_user_config.0.backup_minute = <set>
  pg_user_config.0.backup_retention_days = "0"
  pg_user_config.0.enable_ha_replica_dns = "false"
  pg_user_config.0.ip_filter.0 = "0.0.0.0/0"
  pg_user_config.0.ip_filter.1 = "::/0"
  pg_user_config.0.ip_filter_object.0.network = "0.0.0.0/0"
  pg_user_config.0.ip_filter_object.1.network = "::/0"
  pg_user_config.0.ip_filter_string.0 = "0.0.0.0/0"
  pg_user_config.0.ip_filter_string.1 = "::/0"
  pg_user_config.0.pg.0.io_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_concurrency = "-1"
  pg_user_config.0.pg.0.io_method = "worker"
  pg_user_config.0.pg.0.password_encryption = "scram-sha-256"
  pg_user_config.0.pg_read_replica = "false"
  pg_user_config.0.pg_stat_monitor_enable = "false"
  pg_user_config.0.pg_stat_plans_enable = "false"
  pg_user_config.0.pg_version = <set>
  pg_user_config.0.pglookout.0.max_failover_replication_time_lag = "60"
  pg_user_config.0.work_mem = "4"
  plan = "startup-4"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${pg}"
  service_password = <sensitive>
  service_port = <masked-2>
  service_type = "pg"
  service_uri = <sensitive>
  service_username = "<sensitive>"
  state = <set>
  termination_protection = "false"
```

<details><summary><code>ServiceCreate POST /v1/project/${project}/service</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "project_vpc_id": null,
  "service_integrations": [],
  "service_name": "${pg}",
  "service_type": "pg",
  "static_ips": [],
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "work_mem": 4
  }
}
```

</details>

## 2. R7: change only the timeouts

The state gets them without an API call.

```console
$ terraform apply
```

```diff
 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
     work_mem = 4
   }
+
+  timeouts {
+    update = "30m"
+  }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  state: <set> -> (known after apply)
  timeouts.update: null -> "30m"
state: aiven_pg.foo
+ timeouts.update = "30m"
```

## 3. R8: a computed attribute unknown until apply

`cloud_name` turns out the same, so there is no API call.

```console
$ terraform apply
```

```diff
+resource "terraform_data" "cloud" {
+  input = "google-europe-west1"
+}
+
 resource "aiven_pg" "foo" {
   project                 = "${project}"
-  cloud_name              = "google-europe-west1"
+  cloud_name              = terraform_data.cloud.output
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
     work_mem = 4
   }

   timeouts {
     update = "30m"
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  cloud_name: "google-europe-west1" -> (known after apply)
  components[0].component: "pg" -> (known after apply)
  components[0].connection_uri: "<masked-1>:<masked-2>" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: <masked-2> -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  components[1].component: "pgbouncer" -> (known after apply)
  components[1].connection_uri: "<masked-1>:<masked-3>" -> (known after apply)
  components[1].host: <masked-1> -> (known after apply)
  components[1].port: <masked-3> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "dynamic" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  disk_space_cap: "400GiB" -> (known after apply)
  disk_space_default: "80GiB" -> (known after apply)
  disk_space_step: "10GiB" -> (known after apply)
  disk_space_used: "80GiB" -> (known after apply)
  maintenance_window_enabled: true -> (known after apply)
  pg[0].dbname: <sensitive> -> (known after apply)
  pg[0].host: <sensitive> -> (known after apply)
  pg[0].max_connections: <sensitive> -> (known after apply)
  pg[0].params[0].database_name: <sensitive> -> (known after apply)
  pg[0].params[0].host: <sensitive> -> (known after apply)
  pg[0].params[0].password: <sensitive> -> (known after apply)
  pg[0].params[0].port: <sensitive> -> (known after apply)
  pg[0].params[0].sslmode: <sensitive> -> (known after apply)
  pg[0].params[0].user: <sensitive> -> (known after apply)
  pg[0].password: <sensitive> -> (known after apply)
  pg[0].port: <sensitive> -> (known after apply)
  pg[0].replica_uri: <sensitive> -> (known after apply)
  pg[0].sslmode: <sensitive> -> (known after apply)
  pg[0].uri: <sensitive> -> (known after apply)
  pg[0].uris[0]: <sensitive> -> (known after apply)
  pg[0].user: <sensitive> -> (known after apply)
  service_host: <masked-1> -> (known after apply)
  service_password: <sensitive> -> (known after apply)
  service_port: <masked-2> -> (known after apply)
  service_uri: <sensitive> -> (known after apply)
  service_username: "<sensitive>" -> (known after apply)
  state: <set> -> (known after apply)
plan: + create terraform_data.cloud
state: terraform_data.cloud
  id = <set>
  input = "google-europe-west1"
  output = "google-europe-west1"
```

## 4. R1: change an attribute

```console
$ terraform apply
```

```diff
 resource "terraform_data" "cloud" {
   input = "google-europe-west1"
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = terraform_data.cloud.output
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
-  maintenance_window_time = "10:00:00"
+  maintenance_window_time = "11:00:00"

   pg_user_config {
     work_mem = 4
   }

   timeouts {
     update = "30m"
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  maintenance_window_time: "10:00:00" -> "11:00:00"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- maintenance_window_time = "10:00:00"
+ maintenance_window_time = "11:00:00"
state: data.aiven_pg.foo
- maintenance_window_time = "10:00:00"
+ maintenance_window_time = "11:00:00"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "11:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "work_mem": 4
  }
}
```

</details>

## 5. Change the maintenance window behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${pg} {"maintenance": {"dow": "sunday", "time": "12:00:00"}}
```

## 6. R11: restore the maintenance window

```console
$ terraform apply
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  maintenance_window_dow: "sunday" -> "monday"
  maintenance_window_time: "12:00:00" -> "11:00:00"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "11:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "work_mem": 4
  }
}
```

</details>

## 7. Forget the service

The `removed` block drops the service from the state and keeps it in Aiven. The plan doesn't print it.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "cloud" {
   input = "google-europe-west1"
 }

-resource "aiven_pg" "foo" {
-  project                 = "${project}"
-  cloud_name              = terraform_data.cloud.output
-  plan                    = "startup-4"
-  service_name            = "${pg}"
-  maintenance_window_dow  = "monday"
-  maintenance_window_time = "11:00:00"
+removed {
+  from = aiven_pg.foo

-  pg_user_config {
-    work_mem = 4
-  }
-
-  timeouts {
-    update = "30m"
+  lifecycle {
+    destroy = false
   }
 }
-
-data "aiven_pg" "foo" {
-  project      = aiven_pg.foo.project
-  service_name = aiven_pg.foo.service_name
-}
```

```diff output
plan: no changes
state: - aiven_pg.foo
state: - data.aiven_pg.foo
```

## 8. C2: import the service with a user config

An import reads no user config, so the plan adds the configured options, and the update sends them.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "cloud" {
   input = "google-europe-west1"
 }

-removed {
-  from = aiven_pg.foo
+import {
+  to = aiven_pg.foo
+  id = "${project}/${pg}"
+}

-  lifecycle {
-    destroy = false
+resource "aiven_pg" "foo" {
+  project                 = "${project}"
+  cloud_name              = "google-europe-west1"
+  plan                    = "startup-4"
+  service_name            = "${pg}"
+  maintenance_window_dow  = "monday"
+  maintenance_window_time = "11:00:00"
+
+  pg_user_config {
+    work_mem = 4
   }
 }
+
+data "aiven_pg" "foo" {
+  project      = aiven_pg.foo.project
+  service_name = aiven_pg.foo.service_name
+}
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  components[0].component: "pg" -> (known after apply)
  components[0].connection_uri: "<masked-1>:<masked-2>" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: <masked-2> -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  components[1].component: "pgbouncer" -> (known after apply)
  components[1].connection_uri: "<masked-1>:<masked-3>" -> (known after apply)
  components[1].host: <masked-1> -> (known after apply)
  components[1].port: <masked-3> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "dynamic" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  pg[0].dbname: <sensitive> -> (known after apply)
  pg[0].host: <sensitive> -> (known after apply)
  pg[0].max_connections: <sensitive> -> (known after apply)
  pg[0].params[0].database_name: <sensitive> -> (known after apply)
  pg[0].params[0].host: <sensitive> -> (known after apply)
  pg[0].params[0].password: <sensitive> -> (known after apply)
  pg[0].params[0].port: <sensitive> -> (known after apply)
  pg[0].params[0].sslmode: <sensitive> -> (known after apply)
  pg[0].params[0].user: <sensitive> -> (known after apply)
  pg[0].password: <sensitive> -> (known after apply)
  pg[0].port: <sensitive> -> (known after apply)
  pg[0].replica_uri: <sensitive> -> (known after apply)
  pg[0].sslmode: <sensitive> -> (known after apply)
  pg[0].uri: <sensitive> -> (known after apply)
  pg[0].uris[0]: <sensitive> -> (known after apply)
  pg[0].user: <sensitive> -> (known after apply)
  pg_user_config[0].work_mem: null -> 4
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
  cloud_name = "google-europe-west1"
  components.0.component = "pg"
  components.0.connection_uri = "<masked-1>:<masked-2>"
  components.0.host = <masked-1>
  components.0.port = <masked-2>
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "pgbouncer"
  components.1.connection_uri = "<masked-1>:<masked-3>"
  components.1.host = <masked-1>
  components.1.port = <masked-3>
  components.1.route = "dynamic"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "400GiB"
  disk_space_default = "80GiB"
  disk_space_step = "10GiB"
  disk_space_used = "80GiB"
  id = "${project}/${pg}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "11:00:00"
  pg.0.dbname = <sensitive>
  pg.0.host = <sensitive>
  pg.0.max_connections = <sensitive>
  pg.0.params.0.database_name = <sensitive>
  pg.0.params.0.host = <sensitive>
  pg.0.params.0.password = <sensitive>
  pg.0.params.0.port = <sensitive>
  pg.0.params.0.sslmode = <sensitive>
  pg.0.params.0.user = <sensitive>
  pg.0.password = <sensitive>
  pg.0.port = <sensitive>
  pg.0.sslmode = <sensitive>
  pg.0.uri = <sensitive>
  pg.0.uris.0 = <sensitive>
  pg.0.user = <sensitive>
  pg_user_config.0.work_mem = "4"
  plan = "startup-4"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${pg}"
  service_password = <sensitive>
  service_port = <masked-2>
  service_type = "pg"
  service_uri = <sensitive>
  service_username = "<sensitive>"
  state = <set>
  termination_protection = "false"
state: data.aiven_pg.foo
  cloud_name = "google-europe-west1"
  components.0.component = "pg"
  components.0.connection_uri = "<masked-1>:<masked-2>"
  components.0.host = <masked-1>
  components.0.port = <masked-2>
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "pgbouncer"
  components.1.connection_uri = "<masked-1>:<masked-3>"
  components.1.host = <masked-1>
  components.1.port = <masked-3>
  components.1.route = "dynamic"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "400GiB"
  disk_space_default = "80GiB"
  disk_space_step = "10GiB"
  disk_space_used = "80GiB"
  id = "${project}/${pg}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "11:00:00"
  pg.0.dbname = <sensitive>
  pg.0.host = <sensitive>
  pg.0.max_connections = <sensitive>
  pg.0.params.0.database_name = <sensitive>
  pg.0.params.0.host = <sensitive>
  pg.0.params.0.password = <sensitive>
  pg.0.params.0.port = <sensitive>
  pg.0.params.0.sslmode = <sensitive>
  pg.0.params.0.user = <sensitive>
  pg.0.password = <sensitive>
  pg.0.port = <sensitive>
  pg.0.sslmode = <sensitive>
  pg.0.uri = <sensitive>
  pg.0.uris.0 = <sensitive>
  pg.0.user = <sensitive>
  pg_user_config.0.backup_hour = <set>
  pg_user_config.0.backup_interval_hours = "0"
  pg_user_config.0.backup_minute = <set>
  pg_user_config.0.backup_retention_days = "0"
  pg_user_config.0.enable_ha_replica_dns = "false"
  pg_user_config.0.ip_filter.0 = "0.0.0.0/0"
  pg_user_config.0.ip_filter.1 = "::/0"
  pg_user_config.0.ip_filter_object.0.network = "0.0.0.0/0"
  pg_user_config.0.ip_filter_object.1.network = "::/0"
  pg_user_config.0.ip_filter_string.0 = "0.0.0.0/0"
  pg_user_config.0.ip_filter_string.1 = "::/0"
  pg_user_config.0.pg.0.io_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_concurrency = "-1"
  pg_user_config.0.pg.0.io_method = "worker"
  pg_user_config.0.pg.0.password_encryption = "scram-sha-256"
  pg_user_config.0.pg_read_replica = "false"
  pg_user_config.0.pg_stat_monitor_enable = "false"
  pg_user_config.0.pg_stat_plans_enable = "false"
  pg_user_config.0.pg_version = <set>
  pg_user_config.0.pglookout.0.max_failover_replication_time_lag = "60"
  pg_user_config.0.work_mem = "4"
  plan = "startup-4"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${pg}"
  service_password = <sensitive>
  service_port = <masked-2>
  service_type = "pg"
  service_uri = <sensitive>
  service_username = "<sensitive>"
  state = <set>
  termination_protection = "false"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "11:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "work_mem": 4
  }
}
```

</details>

## 9. Set `cmk_id` to the zero UUID

The zero UUID tells Aiven to detach the customer-managed key. Since this service has none,
the provider records the UUID in Terraform state without updating the service.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "cloud" {
   input = "google-europe-west1"
 }

 import {
   to = aiven_pg.foo
   id = "${project}/${pg}"
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "11:00:00"
+  cmk_id                  = "00000000-0000-0000-0000-000000000000"

   pg_user_config {
     work_mem = 4
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  cmk_id: null -> "00000000-0000-0000-0000-000000000000"
  state: <set> -> (known after apply)
state: aiven_pg.foo
+ cmk_id = "00000000-0000-0000-0000-000000000000"
```

## 10. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${pg}
```
