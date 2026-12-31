# `aiven_pg`: backward compatibility

A service created with v4.68.0, the last release with the SDKv2 resource, applied with the current
provider. SDKv2 stored every option the API returned, and a zero for an unset field of a list item,
e.g. the `description` of an IP filter. The ids in the titles are the rows of
`internal/protocore/PLAN.md`.

1. [Create with v4.68.0](#1-create-with-v4680)
2. [C3, I3: apply with the current provider](#2-c3-i3-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create with v4.68.0

```console
$ terraform apply -provider=4.68.0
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
    backup_hour   = 5
    backup_minute = 30

    ip_filter_object {
      network     = "10.0.0.0/8"
      description = "office"
    }

    ip_filter_object {
      network = "192.168.0.0/16"
    }

    pgbouncer {
      ignore_startup_parameters = ["extra_float_digits"]
    }

    public_access {
      pg = true
    }
  }

  tag {
    key   = "test"
    value = "val"
  }
}
```

```diff output
plan: + create aiven_pg.foo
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
  pg_user_config.0.backup_hour = "5"
  pg_user_config.0.backup_interval_hours = "0"
  pg_user_config.0.backup_minute = "30"
  pg_user_config.0.backup_retention_days = "0"
  pg_user_config.0.enable_ha_replica_dns = "false"
  pg_user_config.0.enable_ipv6 = "false"
  pg_user_config.0.ip_filter_object.0.network = "192.168.0.0/16"
  pg_user_config.0.ip_filter_object.1.description = "office"
  pg_user_config.0.ip_filter_object.1.network = "10.0.0.0/8"
  pg_user_config.0.node_count = "0"
  pg_user_config.0.pg.0.autovacuum_analyze_scale_factor = "0"
  pg_user_config.0.pg.0.autovacuum_analyze_threshold = "0"
  pg_user_config.0.pg.0.autovacuum_freeze_max_age = "0"
  pg_user_config.0.pg.0.autovacuum_max_workers = "0"
  pg_user_config.0.pg.0.autovacuum_naptime = "0"
  pg_user_config.0.pg.0.autovacuum_vacuum_cost_delay = "0"
  pg_user_config.0.pg.0.autovacuum_vacuum_cost_limit = "0"
  pg_user_config.0.pg.0.autovacuum_vacuum_scale_factor = "0"
  pg_user_config.0.pg.0.autovacuum_vacuum_threshold = "0"
  pg_user_config.0.pg.0.bgwriter_delay = "0"
  pg_user_config.0.pg.0.bgwriter_flush_after = "0"
  pg_user_config.0.pg.0.bgwriter_lru_maxpages = "0"
  pg_user_config.0.pg.0.bgwriter_lru_multiplier = "0"
  pg_user_config.0.pg.0.deadlock_timeout = "0"
  pg_user_config.0.pg.0.idle_in_transaction_session_timeout = "0"
  pg_user_config.0.pg.0.io_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_combine_limit = "16"
  pg_user_config.0.pg.0.io_max_concurrency = "-1"
  pg_user_config.0.pg.0.io_method = "worker"
  pg_user_config.0.pg.0.io_workers = "0"
  pg_user_config.0.pg.0.jit = "false"
  pg_user_config.0.pg.0.log_autovacuum_min_duration = "0"
  pg_user_config.0.pg.0.log_min_duration_statement = "0"
  pg_user_config.0.pg.0.log_temp_files = "0"
  pg_user_config.0.pg.0.max_connections = "0"
  pg_user_config.0.pg.0.max_files_per_process = "0"
  pg_user_config.0.pg.0.max_locks_per_transaction = "0"
  pg_user_config.0.pg.0.max_logical_replication_workers = "0"
  pg_user_config.0.pg.0.max_parallel_workers = "0"
  pg_user_config.0.pg.0.max_parallel_workers_per_gather = "0"
  pg_user_config.0.pg.0.max_pred_locks_per_transaction = "0"
  pg_user_config.0.pg.0.max_prepared_transactions = "0"
  pg_user_config.0.pg.0.max_replication_slots = "0"
  pg_user_config.0.pg.0.max_slot_wal_keep_size = "0"
  pg_user_config.0.pg.0.max_stack_depth = "0"
  pg_user_config.0.pg.0.max_standby_archive_delay = "0"
  pg_user_config.0.pg.0.max_standby_streaming_delay = "0"
  pg_user_config.0.pg.0.max_sync_workers_per_subscription = "0"
  pg_user_config.0.pg.0.max_wal_senders = "0"
  pg_user_config.0.pg.0.max_worker_processes = "0"
  pg_user_config.0.pg.0.password_encryption = "scram-sha-256"
  pg_user_config.0.pg.0.pg_partman_bgw__dot__interval = "0"
  pg_user_config.0.pg.0.pg_stat_monitor__dot__pgsm_enable_query_plan = "false"
  pg_user_config.0.pg.0.pg_stat_monitor__dot__pgsm_max_buckets = "0"
  pg_user_config.0.pg.0.temp_file_limit = "0"
  pg_user_config.0.pg.0.track_activity_query_size = "0"
  pg_user_config.0.pg.0.wal_sender_timeout = "0"
  pg_user_config.0.pg.0.wal_writer_delay = "0"
  pg_user_config.0.pg_read_replica = "false"
  pg_user_config.0.pg_stat_monitor_enable = "false"
  pg_user_config.0.pg_stat_plans_enable = "false"
  pg_user_config.0.pg_version = <set>
  pg_user_config.0.pgbouncer.0.autodb_idle_timeout = "3600"
  pg_user_config.0.pgbouncer.0.autodb_max_db_connections = "0"
  pg_user_config.0.pgbouncer.0.autodb_pool_mode = "transaction"
  pg_user_config.0.pgbouncer.0.autodb_pool_size = "0"
  pg_user_config.0.pgbouncer.0.ignore_startup_parameters.0 = "extra_float_digits"
  pg_user_config.0.pgbouncer.0.max_prepared_statements = "100"
  pg_user_config.0.pgbouncer.0.min_pool_size = "0"
  pg_user_config.0.pgbouncer.0.server_connect_timeout = "0"
  pg_user_config.0.pgbouncer.0.server_idle_timeout = "600"
  pg_user_config.0.pgbouncer.0.server_lifetime = "3600"
  pg_user_config.0.pgbouncer.0.server_login_retry = "0"
  pg_user_config.0.pgbouncer.0.server_reset_query_always = "false"
  pg_user_config.0.pglookout.0.max_failover_replication_time_lag = "60"
  pg_user_config.0.public_access.0.pg = "true"
  pg_user_config.0.public_access.0.pgbouncer = "false"
  pg_user_config.0.public_access.0.prometheus = "false"
  pg_user_config.0.service_log = "false"
  pg_user_config.0.shared_buffers_percentage = "0"
  pg_user_config.0.static_ips = "false"
  pg_user_config.0.work_mem = "0"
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
  tag.0.key = "test"
  tag.0.value = "val"
  termination_protection = "false"
```

## 2. C3, I3: apply with the current provider

The configured options have no diff. The plan drops the `pg` and `pglookout` blocks, which SDKv2 stored
and the config doesn't have, without an API call. The state drops the zeros SDKv2 stored for the
options the API doesn't return.

```console
$ terraform apply
```

```diff output
plan: ~ update aiven_pg.foo
  pg_user_config[0].pg[0].io_combine_limit: 16 -> null
  pg_user_config[0].pg[0].io_max_combine_limit: 16 -> null
  pg_user_config[0].pg[0].io_max_concurrency: -1 -> null
  pg_user_config[0].pg[0].io_method: "worker" -> null
  pg_user_config[0].pg[0].password_encryption: "scram-sha-256" -> null
  pg_user_config[0].pglookout[0].max_failover_replication_time_lag: 60 -> null
  state: <set> -> (known after apply)
state: aiven_pg.foo
- pg_user_config.0.backup_interval_hours = "0"
- pg_user_config.0.backup_retention_days = "0"
- pg_user_config.0.enable_ipv6 = "false"
- pg_user_config.0.node_count = "0"
- pg_user_config.0.pg.0.autovacuum_analyze_scale_factor = "0"
- pg_user_config.0.pg.0.autovacuum_analyze_threshold = "0"
- pg_user_config.0.pg.0.autovacuum_freeze_max_age = "0"
- pg_user_config.0.pg.0.autovacuum_max_workers = "0"
- pg_user_config.0.pg.0.autovacuum_naptime = "0"
- pg_user_config.0.pg.0.autovacuum_vacuum_cost_delay = "0"
- pg_user_config.0.pg.0.autovacuum_vacuum_cost_limit = "0"
- pg_user_config.0.pg.0.autovacuum_vacuum_scale_factor = "0"
- pg_user_config.0.pg.0.autovacuum_vacuum_threshold = "0"
- pg_user_config.0.pg.0.bgwriter_delay = "0"
- pg_user_config.0.pg.0.bgwriter_flush_after = "0"
- pg_user_config.0.pg.0.bgwriter_lru_maxpages = "0"
- pg_user_config.0.pg.0.bgwriter_lru_multiplier = "0"
- pg_user_config.0.pg.0.deadlock_timeout = "0"
- pg_user_config.0.pg.0.idle_in_transaction_session_timeout = "0"
- pg_user_config.0.pg.0.io_combine_limit = "16"
- pg_user_config.0.pg.0.io_max_combine_limit = "16"
- pg_user_config.0.pg.0.io_max_concurrency = "-1"
- pg_user_config.0.pg.0.io_method = "worker"
- pg_user_config.0.pg.0.io_workers = "0"
- pg_user_config.0.pg.0.jit = "false"
- pg_user_config.0.pg.0.log_autovacuum_min_duration = "0"
- pg_user_config.0.pg.0.log_min_duration_statement = "0"
- pg_user_config.0.pg.0.log_temp_files = "0"
- pg_user_config.0.pg.0.max_connections = "0"
- pg_user_config.0.pg.0.max_files_per_process = "0"
- pg_user_config.0.pg.0.max_locks_per_transaction = "0"
- pg_user_config.0.pg.0.max_logical_replication_workers = "0"
- pg_user_config.0.pg.0.max_parallel_workers = "0"
- pg_user_config.0.pg.0.max_parallel_workers_per_gather = "0"
- pg_user_config.0.pg.0.max_pred_locks_per_transaction = "0"
- pg_user_config.0.pg.0.max_prepared_transactions = "0"
- pg_user_config.0.pg.0.max_replication_slots = "0"
- pg_user_config.0.pg.0.max_slot_wal_keep_size = "0"
- pg_user_config.0.pg.0.max_stack_depth = "0"
- pg_user_config.0.pg.0.max_standby_archive_delay = "0"
- pg_user_config.0.pg.0.max_standby_streaming_delay = "0"
- pg_user_config.0.pg.0.max_sync_workers_per_subscription = "0"
- pg_user_config.0.pg.0.max_wal_senders = "0"
- pg_user_config.0.pg.0.max_worker_processes = "0"
- pg_user_config.0.pg.0.password_encryption = "scram-sha-256"
- pg_user_config.0.pg.0.pg_partman_bgw__dot__interval = "0"
- pg_user_config.0.pg.0.pg_stat_monitor__dot__pgsm_enable_query_plan = "false"
- pg_user_config.0.pg.0.pg_stat_monitor__dot__pgsm_max_buckets = "0"
- pg_user_config.0.pg.0.temp_file_limit = "0"
- pg_user_config.0.pg.0.track_activity_query_size = "0"
- pg_user_config.0.pg.0.wal_sender_timeout = "0"
- pg_user_config.0.pg.0.wal_writer_delay = "0"
- pg_user_config.0.pg_read_replica = "false"
- pg_user_config.0.pgbouncer.0.autodb_max_db_connections = "0"
- pg_user_config.0.pgbouncer.0.server_connect_timeout = "0"
- pg_user_config.0.pgbouncer.0.server_login_retry = "0"
- pg_user_config.0.pglookout.0.max_failover_replication_time_lag = "60"
- pg_user_config.0.public_access.0.pgbouncer = "false"
- pg_user_config.0.public_access.0.prometheus = "false"
- pg_user_config.0.service_log = "false"
- pg_user_config.0.shared_buffers_percentage = "0"
- pg_user_config.0.static_ips = "false"
- pg_user_config.0.work_mem = "0"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${pg}
```
