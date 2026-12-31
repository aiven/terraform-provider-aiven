# `aiven_pg`: nested blocks and lists of the user config

The API merges a nested block and replaces a list whole. It keeps a removed block, list or option:
the data source shows them. The ids in the titles are the rows of `internal/protocore/PLAN.md`.

1. [L1, N3: create with blocks and lists](#1-l1-n3-create-with-blocks-and-lists)
2. [N3: replace an option of a block](#2-n3-replace-an-option-of-a-block)
3. [L1: add an item to a list](#3-l1-add-an-item-to-a-list)
4. [L2: reorder a list](#4-l2-reorder-a-list)
5. [L3: reorder a set](#5-l3-reorder-a-set)
6. [L4: remove a list](#6-l4-remove-a-list)
7. [L5: set a list to empty](#7-l5-set-a-list-to-empty)
8. [N1: remove a block](#8-n1-remove-a-block)
9. [N2: add an empty block](#9-n2-add-an-empty-block)
10. [Destroy](#10-destroy)

## 1. L1, N3: create with blocks and lists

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
    ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

    pgbouncer {
      autodb_idle_timeout       = 1800
      ignore_startup_parameters = ["extra_float_digits"]
    }

    public_access {
      pg = true
    }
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
  components.1.component = "pg"
  components.1.connection_uri = "<masked-3>:<masked-2>"
  components.1.host = <masked-3>
  components.1.port = <masked-2>
  components.1.route = "public"
  components.1.ssl = "true"
  components.1.usage = "primary"
  components.2.component = "pgbouncer"
  components.2.connection_uri = "<masked-1>:<masked-4>"
  components.2.host = <masked-1>
  components.2.port = <masked-4>
  components.2.route = "dynamic"
  components.2.ssl = "true"
  components.2.usage = "primary"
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
  pg_user_config.0.ip_filter.0 = "10.0.0.0/8"
  pg_user_config.0.ip_filter.1 = "192.168.0.0/16"
  pg_user_config.0.pgbouncer.0.autodb_idle_timeout = "1800"
  pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "extra_float_digits"
  pg_user_config.0.public_access.0.pg = "true"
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
  components.1.component = "pg"
  components.1.connection_uri = "<masked-3>:<masked-2>"
  components.1.host = <masked-3>
  components.1.port = <masked-2>
  components.1.route = "public"
  components.1.ssl = "true"
  components.1.usage = "primary"
  components.2.component = "pgbouncer"
  components.2.connection_uri = "<masked-1>:<masked-4>"
  components.2.host = <masked-1>
  components.2.port = <masked-4>
  components.2.route = "dynamic"
  components.2.ssl = "true"
  components.2.usage = "primary"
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
  pg_user_config.0.ip_filter.0 = "10.0.0.0/8"
  pg_user_config.0.ip_filter.1 = "192.168.0.0/16"
  pg_user_config.0.ip_filter_object.0.network = "10.0.0.0/8"
  pg_user_config.0.ip_filter_object.1.network = "192.168.0.0/16"
  pg_user_config.0.ip_filter_string.0 = "10.0.0.0/8"
  pg_user_config.0.ip_filter_string.1 = "192.168.0.0/16"
  pg_user_config.0.pg.0.io_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_concurrency = "-1"
  pg_user_config.0.pg.0.io_method = "worker"
  pg_user_config.0.pg.0.password_encryption = "scram-sha-256"
  pg_user_config.0.pg_read_replica = "false"
  pg_user_config.0.pg_stat_monitor_enable = "false"
  pg_user_config.0.pg_stat_plans_enable = "false"
  pg_user_config.0.pg_version = <set>
  pg_user_config.0.pgbouncer.0.autodb_idle_timeout = "1800"
  pg_user_config.0.pgbouncer.0.autodb_pool_mode = "transaction"
  pg_user_config.0.pgbouncer.0.autodb_pool_size = "0"
  pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "extra_float_digits"
  pg_user_config.0.pgbouncer.0.max_prepared_statements = "100"
  pg_user_config.0.pgbouncer.0.min_pool_size = "0"
  pg_user_config.0.pgbouncer.0.server_idle_timeout = "600"
  pg_user_config.0.pgbouncer.0.server_lifetime = "3600"
  pg_user_config.0.pgbouncer.0.server_reset_query_always = "false"
  pg_user_config.0.pglookout.0.max_failover_replication_time_lag = "60"
  pg_user_config.0.public_access.0.pg = "true"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "autodb_idle_timeout": 1800,
      "ignore_startup_parameters": [
        "extra_float_digits"
      ]
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 2. N3: replace an option of a block

The update sends `min_pool_size` without `autodb_idle_timeout`, which the API keeps.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
-      autodb_idle_timeout       = 1800
       ignore_startup_parameters = ["extra_float_digits"]
+      min_pool_size             = 1
     }

     public_access {
       pg = true
     }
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
  components[1].component: "pg" -> (known after apply)
  components[1].connection_uri: "<masked-3>:<masked-2>" -> (known after apply)
  components[1].host: <masked-3> -> (known after apply)
  components[1].port: <masked-2> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  components[2].component: "pgbouncer" -> (known after apply)
  components[2].connection_uri: "<masked-1>:<masked-4>" -> (known after apply)
  components[2].host: <masked-1> -> (known after apply)
  components[2].port: <masked-4> -> (known after apply)
  components[2].privatelink_connection_id: "" -> (known after apply)
  components[2].route: "dynamic" -> (known after apply)
  components[2].ssl: true -> (known after apply)
  components[2].usage: "primary" -> (known after apply)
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
  pg_user_config[0].pgbouncer[0].min_pool_size: null -> 1
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
+ pg_user_config.0.pgbouncer.0.min_pool_size = "1"
state: data.aiven_pg.foo
- pg_user_config.0.pgbouncer.0.min_pool_size = "0"
+ pg_user_config.0.pgbouncer.0.min_pool_size = "1"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "ignore_startup_parameters": [
        "extra_float_digits"
      ],
      "min_pool_size": 1
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 3. L1: add an item to a list

The update sends the whole list.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
-      ignore_startup_parameters = ["extra_float_digits"]
+      ignore_startup_parameters = ["extra_float_digits", "search_path"]
       min_pool_size             = 1
     }

     public_access {
       pg = true
     }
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
  components[1].component: "pg" -> (known after apply)
  components[1].connection_uri: "<masked-3>:<masked-2>" -> (known after apply)
  components[1].host: <masked-3> -> (known after apply)
  components[1].port: <masked-2> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  components[2].component: "pgbouncer" -> (known after apply)
  components[2].connection_uri: "<masked-1>:<masked-4>" -> (known after apply)
  components[2].host: <masked-1> -> (known after apply)
  components[2].port: <masked-4> -> (known after apply)
  components[2].privatelink_connection_id: "" -> (known after apply)
  components[2].route: "dynamic" -> (known after apply)
  components[2].ssl: true -> (known after apply)
  components[2].usage: "primary" -> (known after apply)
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
  pg_user_config[0].pgbouncer[0].ignore_startup_parameters[1]: null -> "search_path"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "search_path"
state: data.aiven_pg.foo
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "search_path"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "ignore_startup_parameters": [
        "extra_float_digits",
        "search_path"
      ],
      "min_pool_size": 1
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 4. L2: reorder a list

The order of a list is a change.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
-      ignore_startup_parameters = ["extra_float_digits", "search_path"]
+      ignore_startup_parameters = ["search_path", "extra_float_digits"]
       min_pool_size             = 1
     }

     public_access {
       pg = true
     }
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
  components[1].component: "pg" -> (known after apply)
  components[1].connection_uri: "<masked-3>:<masked-2>" -> (known after apply)
  components[1].host: <masked-3> -> (known after apply)
  components[1].port: <masked-2> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  components[2].component: "pgbouncer" -> (known after apply)
  components[2].connection_uri: "<masked-1>:<masked-4>" -> (known after apply)
  components[2].host: <masked-1> -> (known after apply)
  components[2].port: <masked-4> -> (known after apply)
  components[2].privatelink_connection_id: "" -> (known after apply)
  components[2].route: "dynamic" -> (known after apply)
  components[2].ssl: true -> (known after apply)
  components[2].usage: "primary" -> (known after apply)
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
  pg_user_config[0].pgbouncer[0].ignore_startup_parameters[0]: "extra_float_digits" -> "search_path"
  pg_user_config[0].pgbouncer[0].ignore_startup_parameters[1]: "search_path" -> "extra_float_digits"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "extra_float_digits"
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "search_path"
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "search_path"
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "extra_float_digits"
state: data.aiven_pg.foo
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "extra_float_digits"
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "search_path"
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "search_path"
+ pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "extra_float_digits"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "ignore_startup_parameters": [
        "search_path",
        "extra_float_digits"
      ],
      "min_pool_size": 1
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 5. L3: reorder a set

`ip_filter` is a set, so its order doesn't matter.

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
-    ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]
+    ip_filter = ["192.168.0.0/16", "10.0.0.0/8"]

     pgbouncer {
       ignore_startup_parameters = ["search_path", "extra_float_digits"]
       min_pool_size             = 1
     }

     public_access {
       pg = true
     }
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

## 6. L4: remove a list

The update sends `min_pool_size` without the list, which the API keeps.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
-      ignore_startup_parameters = ["search_path", "extra_float_digits"]
-      min_pool_size             = 1
+      min_pool_size = 2
     }

     public_access {
       pg = true
     }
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
  components[1].component: "pg" -> (known after apply)
  components[1].connection_uri: "<masked-3>:<masked-2>" -> (known after apply)
  components[1].host: <masked-3> -> (known after apply)
  components[1].port: <masked-2> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  components[2].component: "pgbouncer" -> (known after apply)
  components[2].connection_uri: "<masked-1>:<masked-4>" -> (known after apply)
  components[2].host: <masked-1> -> (known after apply)
  components[2].port: <masked-4> -> (known after apply)
  components[2].privatelink_connection_id: "" -> (known after apply)
  components[2].route: "dynamic" -> (known after apply)
  components[2].ssl: true -> (known after apply)
  components[2].usage: "primary" -> (known after apply)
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
  pg_user_config[0].pgbouncer[0].min_pool_size: 1 -> 2
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.pgbouncer.0.min_pool_size = "1"
+ pg_user_config.0.pgbouncer.0.min_pool_size = "2"
state: data.aiven_pg.foo
- pg_user_config.0.pgbouncer.0.min_pool_size = "1"
+ pg_user_config.0.pgbouncer.0.min_pool_size = "2"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "min_pool_size": 2
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 7. L5: set a list to empty

Unlike a removed list, `[]` clears it.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
-      min_pool_size = 2
+      ignore_startup_parameters = []
+      min_pool_size             = 2
     }

     public_access {
       pg = true
     }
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
  components[1].component: "pg" -> (known after apply)
  components[1].connection_uri: "<masked-3>:<masked-2>" -> (known after apply)
  components[1].host: <masked-3> -> (known after apply)
  components[1].port: <masked-2> -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  components[2].component: "pgbouncer" -> (known after apply)
  components[2].connection_uri: "<masked-1>:<masked-4>" -> (known after apply)
  components[2].host: <masked-1> -> (known after apply)
  components[2].port: <masked-4> -> (known after apply)
  components[2].privatelink_connection_id: "" -> (known after apply)
  components[2].route: "dynamic" -> (known after apply)
  components[2].ssl: true -> (known after apply)
  components[2].usage: "primary" -> (known after apply)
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
  pg_user_config[0].pgbouncer[0].ignore_startup_parameters[0]: "search_path" -> null
  pg_user_config[0].pgbouncer[0].ignore_startup_parameters[1]: "extra_float_digits" -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${pg} {…}
state: aiven_pg.foo
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "search_path"
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "extra_float_digits"
state: data.aiven_pg.foo
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "search_path"
- pg_user_config.0.pgbouncer.0.ignore_startup_parameters.1 = "extra_float_digits"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ],
    "pgbouncer": {
      "ignore_startup_parameters": [],
      "min_pool_size": 2
    },
    "public_access": {
      "pg": true
    }
  }
}
```

</details>

## 8. N1: remove a block

The state drops `public_access`. The data source shows that the API keeps `pg = true`.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
       ignore_startup_parameters = []
       min_pool_size             = 2
     }
-
-    public_access {
-      pg = true
-    }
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
  pg_user_config[0].public_access[0].pg: true -> null
  state: <set> -> (known after apply)
state: aiven_pg.foo
- pg_user_config.0.public_access.0.pg = "true"
```

## 9. N2: add an empty block

The state gets the block. It has no option to send, and the API keeps `pg = true`.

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
     ip_filter = ["10.0.0.0/8", "192.168.0.0/16"]

     pgbouncer {
       ignore_startup_parameters = []
       min_pool_size             = 2
     }
+
+    public_access {}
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
  state: <set> -> (known after apply)
```

## 10. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${pg}
```
