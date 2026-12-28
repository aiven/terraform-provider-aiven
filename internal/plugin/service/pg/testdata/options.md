# `aiven_pg`: user config options

Options defined, changed, removed and changed outside Terraform. An update sends the configured
options only, and the API keeps the ones it doesn't get: a removed option keeps its value. The data
source shows what the API has. The ids in the titles are the rows of `internal/protocore/PLAN.md`.

1. [C1, O1: create with options](#1-c1-o1-create-with-options)
2. [O2: change the options to zeros](#2-o2-change-the-options-to-zeros)
3. [O8: change a create-only option](#3-o8-change-a-create-only-option)
4. [O3, O9: remove options](#4-o3-o9-remove-options)
5. [O7: change another option](#5-o7-change-another-option)
6. [Change a removed option behind Terraform's back](#6-change-a-removed-option-behind-terraforms-back)
7. [O5: plan with the removed option changed](#7-o5-plan-with-the-removed-option-changed)
8. [Change a configured option behind Terraform's back](#8-change-a-configured-option-behind-terraforms-back)
9. [O4: restore the configured option](#9-o4-restore-the-configured-option)
10. [O6: set an option unknown until apply](#10-o6-set-an-option-unknown-until-apply)
11. [O10: set an option with a dot in its name](#11-o10-set-an-option-with-a-dot-in-its-name)
12. [O12: change an ignored option](#12-o12-change-an-ignored-option)
13. [O12: change another option too](#13-o12-change-another-option-too)
14. [O11: remove the user config](#14-o11-remove-the-user-config)
15. [Destroy](#15-destroy)

## 1. C1, O1: create with options

The create sends the configured options, the create-only `admin_username` too.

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
    admin_username = "scriptadmin"
    backup_hour    = 5
    backup_minute  = 30
    service_log    = true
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
  pg_user_config.0.admin_username = "<sensitive>"
  pg_user_config.0.backup_hour = "5"
  pg_user_config.0.backup_minute = "30"
  pg_user_config.0.service_log = "true"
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
  pg_user_config.0.backup_hour = "5"
  pg_user_config.0.backup_interval_hours = "0"
  pg_user_config.0.backup_minute = "30"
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
  pg_user_config.0.service_log = "true"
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
    "admin_username": "<sensitive>",
    "backup_hour": 5,
    "backup_minute": 30,
    "service_log": true
  }
}
```

</details>

## 2. O2: change the options to zeros

`0` and `false` are values: the update sends them.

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
     admin_username = "scriptadmin"
-    backup_hour    = 5
-    backup_minute  = 30
-    service_log    = true
+    backup_hour    = 0
+    backup_minute  = 0
+    service_log    = false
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
  pg_user_config[0].backup_hour: 5 -> 0
  pg_user_config[0].backup_minute: 30 -> 0
  pg_user_config[0].service_log: true -> false
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.backup_hour = "5"
+ pg_user_config.0.backup_hour = "0"
- pg_user_config.0.backup_minute = "30"
+ pg_user_config.0.backup_minute = "0"
- pg_user_config.0.service_log = "true"
+ pg_user_config.0.service_log = "false"
state: data.aiven_pg.foo
- pg_user_config.0.backup_hour = "5"
+ pg_user_config.0.backup_hour = "0"
- pg_user_config.0.backup_minute = "30"
+ pg_user_config.0.backup_minute = "0"
- pg_user_config.0.service_log = "true"
+ pg_user_config.0.service_log = "false"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_hour": 0,
    "backup_minute": 0,
    "service_log": false
  }
}
```

</details>

## 3. O8: change a create-only option

The plan replaces the service.

```console
$ terraform plan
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
-    admin_username = "scriptadmin"
+    admin_username = "otheradmin"
     backup_hour    = 0
     backup_minute  = 0
     service_log    = false
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: -/+ replace aiven_pg.foo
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
  id: "${project}/${pg}" -> (known after apply)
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
  pg_user_config[0].admin_username: "<sensitive>" -> "otheradmin" (forces replacement)
  service_host: <masked-1> -> (known after apply)
  service_password: <sensitive> -> (known after apply)
  service_port: <masked-2> -> (known after apply)
  service_uri: <sensitive> -> (known after apply)
  service_username: "<sensitive>" -> (known after apply)
  state: <set> -> (known after apply)
```

## 4. O3, O9: remove options

The options keep their values, so there is nothing to change. `backup_minute` stays, as an empty
block is another case.

```console
$ terraform plan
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
-    admin_username = "scriptadmin"
-    backup_hour    = 0
-    backup_minute  = 0
-    service_log    = false
+    backup_minute = 0
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: no changes
```

## 5. O7: change another option

The update sends `backup_minute` and `work_mem` only. The API keeps `backup_hour` and `service_log`.
The options the state never had are known after the apply.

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
-    admin_username = "scriptadmin"
-    backup_hour    = 0
-    backup_minute  = 0
-    service_log    = false
+    backup_minute = 0
+    work_mem      = 4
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
+ pg_user_config.0.work_mem = "4"
state: data.aiven_pg.foo
+ pg_user_config.0.work_mem = "4"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_minute": 0,
    "work_mem": 4
  }
}
```

</details>

## 6. Change a removed option behind Terraform's back

`backup_hour` is in the state, but not in the config.

```console
$ api PUT /v1/project/${project}/service/${pg} {"user_config": {"backup_hour": 7}}
```

## 7. O5: plan with the removed option changed

The state takes the new value, which is not a change.

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 8. Change a configured option behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${pg} {"user_config": {"work_mem": 8}}
```

## 9. O4: restore the configured option

The update sets `work_mem` back to 4. The API keeps `backup_hour = 7`.

```console
$ terraform apply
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
  pg_user_config[0].work_mem: 8 -> 4
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.backup_hour = "0"
+ pg_user_config.0.backup_hour = "7"
state: data.aiven_pg.foo
- pg_user_config.0.backup_hour = "0"
+ pg_user_config.0.backup_hour = "7"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_minute": 0,
    "work_mem": 4
  }
}
```

</details>

## 10. O6: set an option unknown until apply

```console
$ terraform apply
```

```diff
+resource "terraform_data" "work_mem" {
+  input = 5
+}
+
 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
     backup_minute = 0
-    work_mem      = 4
+    work_mem      = terraform_data.work_mem.output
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
  pg_user_config[0].work_mem: 4 -> (known after apply)
  state: <set> -> (known after apply)
plan: + create terraform_data.work_mem
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.work_mem = "4"
+ pg_user_config.0.work_mem = "5"
state: data.aiven_pg.foo
- pg_user_config.0.work_mem = "4"
+ pg_user_config.0.work_mem = "5"
state: terraform_data.work_mem
  id = <set>
  input = "5"
  output = "5"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_minute": 0,
    "work_mem": 5
  }
}
```

</details>

## 11. O10: set an option with a dot in its name

The update sends it as `pg_stat_statements.track`.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "work_mem" {
   input = 5
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
     backup_minute = 0
     work_mem      = terraform_data.work_mem.output
+
+    pg {
+      pg_stat_statements__dot__track = "all"
+    }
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
  pg_user_config[0].pg[0].pg_stat_statements__dot__track: null -> "all"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
+ pg_user_config.0.pg.0.pg_stat_statements__dot__track = "all"
state: data.aiven_pg.foo
+ pg_user_config.0.pg.0.pg_stat_statements__dot__track = "all"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_minute": 0,
    "pg": {
      "pg_stat_statements.track": "all"
    },
    "work_mem": 5
  }
}
```

</details>

## 12. O12: change an ignored option

```console
$ terraform plan
```

```diff
 resource "terraform_data" "work_mem" {
   input = 5
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
     backup_minute = 0
-    work_mem      = terraform_data.work_mem.output
+    work_mem      = 6

     pg {
       pg_stat_statements__dot__track = "all"
     }
+  }
+
+  lifecycle {
+    ignore_changes = [pg_user_config[0].work_mem]
   }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: no changes
```

## 13. O12: change another option too

The update sends the state value of the ignored `work_mem`, 5 and not 6.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "work_mem" {
   input = 5
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   pg_user_config {
+    backup_hour   = 6
     backup_minute = 0
-    work_mem      = terraform_data.work_mem.output
+    work_mem      = 6

     pg {
       pg_stat_statements__dot__track = "all"
     }
+  }
+
+  lifecycle {
+    ignore_changes = [pg_user_config[0].work_mem]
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
  pg_user_config[0].backup_hour: 7 -> 6
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.backup_hour = "7"
+ pg_user_config.0.backup_hour = "6"
state: data.aiven_pg.foo
- pg_user_config.0.backup_hour = "7"
+ pg_user_config.0.backup_hour = "6"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${pg}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 81920,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-4",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "backup_hour": 6,
    "backup_minute": 0,
    "pg": {
      "pg_stat_statements.track": "all"
    },
    "work_mem": 5
  }
}
```

</details>

## 14. O11: remove the user config

The state drops the block without an API call. The data source shows that the API keeps every option.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "work_mem" {
   input = 5
 }

 resource "aiven_pg" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-4"
   service_name            = "${pg}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"
-
-  pg_user_config {
-    backup_hour   = 6
-    backup_minute = 0
-    work_mem      = 6
-
-    pg {
-      pg_stat_statements__dot__track = "all"
-    }
-  }
-
-  lifecycle {
-    ignore_changes = [pg_user_config[0].work_mem]
-  }
 }

 data "aiven_pg" "foo" {
   project      = aiven_pg.foo.project
   service_name = aiven_pg.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_pg.foo
plan: ~ update aiven_pg.foo
  pg_user_config[0].admin_username: "<sensitive>" -> null
  pg_user_config[0].backup_hour: 6 -> null
  pg_user_config[0].backup_minute: 0 -> null
  pg_user_config[0].pg[0].pg_stat_statements__dot__track: "all" -> null
  pg_user_config[0].service_log: false -> null
  pg_user_config[0].work_mem: 5 -> null
  state: <set> -> (known after apply)
state: aiven_pg.foo
- pg_user_config.0.admin_username = "<sensitive>"
- pg_user_config.0.backup_hour = "6"
- pg_user_config.0.backup_minute = "0"
- pg_user_config.0.pg.0.pg_stat_statements__dot__track = "all"
- pg_user_config.0.service_log = "false"
- pg_user_config.0.work_mem = "5"
```

## 15. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${pg}
```
