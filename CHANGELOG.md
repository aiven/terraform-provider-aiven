 ---
title: Changelog
parent: README
nav_order: 1
---

# Changelog

<!-- Writing rules, section names and the commit type mapping: CONTRIBUTING.md#changelog -->
<!-- Always keep the following header in place: -->

<!--## [MAJOR.MINOR.PATCH] - YYYY-MM-DD -->

## [MAJOR.MINOR.PATCH] - YYYY-MM-DD

### Action required

- `aiven_kafka_schema` subjects imported with SDKv2: if the upgrade plan reports a type conflict, remove `schema_type` from the configuration or set it to the type reported by the registry.
- `aiven_byoc_aws_provision`: a create that failed or timed out on an earlier version may have left the resource tainted, and the next apply replaces it, which deletes the custom cloud environment. If the plan replaces it, confirm the environment is healthy and run `terraform untaint` on the resource. Then plan again, and apply only if the plan no longer replaces it.
- `aiven_billing_group`: the API deprecated billing groups and no longer creates or updates them, so an apply that creates or changes the resource fails. Existing billing groups can still be read and deleted. To migrate, import each billing group as `aiven_organization_billing_group`, then run `terraform state rm` on the `aiven_billing_group` resources before you remove them from the configuration: removing them from the configuration first deletes the billing groups. See [Migrate to `aiven_organization_billing_group`](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/update-deprecated-resources#migrate-to-aiven_organization_billing_group).
- `aiven_grafana`: the v3 state upgrader is removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_grafana`: when you plan with `-refresh=false`, run `terraform apply -refresh-only` once after upgrading, then plan again. Applying a plan made from the state SDKv2 wrote, without a refresh, can power on a stopped service or fail during the update.
- `aiven_grafana`: `cloud_name = ""` fails at plan time. Remove `cloud_name` or set it to `null`, the service keeps its cloud.
- `aiven_grafana`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_grafana`, `aiven_kafka`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_opensearch`, `aiven_pg`: the v3 state upgraders are removed. When upgrading from v3, first run `terraform apply -refresh-only` with v4.65.1, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).

### New

- `aiven_opensearch` fields `opensearch_user_config.custom_keystores` and `opensearch_user_config.custom_repos`: their `settings` block validates at plan time that its attributes match one object-storage type.

### Improved

- `aiven_kafka_schema`: migrate the resource and data source to the Plugin Framework. When `schema` differs from the state only in formatting, e.g., a heredoc, the first plan after upgrading has an in-place update that changes the state only. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide. `schema_type` is read from the API, so it's set after an import and in the data source, and removing it keeps the current type instead of replacing the resource with an `AVRO` one. A `compatibility_level` removed outside Terraform shows as a change. Operations fail early when the Kafka service is powered off. The compatibility error names the subject and the version it was checked against. [#200](https://github.com/aiven/terraform-provider-aiven/issues/200)
- `aiven_kafka_schema_configuration`: migrate the resource and data source to the Plugin Framework. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide. The data source no longer has the never-set `subject_name`, `schema`, `schema_type`, `version` and `references` attributes. Creating the resource without `compatibility_level` keeps the service's current level. Operations fail early when the Kafka service is powered off, and create fails when the schema registry is disabled.
- `aiven_kafka_quota`: migrate to the Plugin Framework. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide. Create, read, and update fail early when the Kafka service is powered off. Removing `consumer_byte_rate`, `producer_byte_rate` or `request_percentage` from the configuration, while another one stays, removes that limit instead of sending `0`. The API, not the plan, rejects negative rates and a `request_percentage` above 100.
- Plugin Framework resources: a timeout while waiting after a create, update or delete reports the last reason on one line, e.g., `context deadline exceeded: resource is not in the desired state: ...`, instead of a numbered list of errors.
- `aiven_kafka_connect_custom_plugin_file` resource field `plugin_classes.plugin_class_type` (enum): add `converter`, `header_converter` and `predicate`
- `aiven_service_integration` resource and data source field `integration_type` (enum): add `context_catalog_postgresql`
- `aiven_grafana`: migrate the resource and data source to the Plugin Framework. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide. Changes:
  * The state has only the user config options in the configuration, not the API defaults. Removing an option keeps the API value, e.g., removing `alerting_enabled = true` keeps `true`. So does removing every block of a list, as in SDKv2. Removing every `ip_filter_object` sends an empty list, also as in SDKv2, which clears the IP filter and requires `AIVEN_ALLOW_IP_FILTER_PURGE`, unless they have only the default networks, `0.0.0.0/0` and `::/0`, which the API keeps. SDKv2 cleared them too. A field removed from an `ip_filter_object`, e.g., `description`, is planned as known after apply, and the update clears it, as in SDKv2. Removing the whole block shows a change that updates only the state: the API keeps the options, including a custom `ip_filter` that SDKv2 cleared.
  * When the configuration doesn't have a user config block SDKv2 stored, e.g., `grafana_user_config` or its `public_access` block, the first plan after the upgrade shows an in-place change that removes it. The Plugin Framework can't keep a block missing in the configuration. It's safe to apply after a refresh: when nothing else changes, the provider updates only the state and doesn't update the service.
  * An empty string is null in the state, except `project_vpc_id` and `disk_space`, which keep the `""` of the configuration or the SDKv2 state, and a `tag` value, which keeps `""`.
- `aiven_grafana`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_grafana`, `aiven_kafka`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_grafana`, `aiven_kafka`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_opensearch`, `aiven_pg`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_opensearch`, `aiven_pg`, `aiven_thanos`: migrate the resources and data sources to the Plugin Framework. Changes:
- `aiven_clickhouse`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`, `aiven_mysql`, `aiven_opensearch`, `aiven_pg`, `aiven_thanos`, `aiven_valkey`: migrate the resources and data sources to the Plugin Framework. Changes:
  * The state has only the user config options in the configuration, not the API defaults. Removing an option keeps the API value, e.g., removing `alerting_enabled = true` keeps `true`. So does removing every block of a list, as in SDKv2. Removing every `ip_filter_object` sends an empty list, also as in SDKv2, which clears the IP filter and requires `AIVEN_ALLOW_IP_FILTER_PURGE`. Removing the whole block shows a change that updates only the state: the API keeps the options, including a custom `ip_filter` that SDKv2 cleared.
  * The first plan after the upgrade might show an in-place change that removes the user config blocks SDKv2 stored but the configuration doesn't have, e.g., `grafana_user_config` or its `public_access` block. The Plugin Framework can't keep a block missing in the configuration. It's safe to apply: when nothing else changes, the provider updates only the state and doesn't call the API.
  * An empty string is null in the state, except `project_vpc_id` and `disk_space`, which keep the `""` of the configuration or the SDKv2 state.
  * Setting only `maintenance_window_dow` or `maintenance_window_time` sends it, and the API keeps the other value. SDKv2 sent neither.
  * A disk resized outside Terraform shows as a `disk_space` change when the configuration sets `disk_space`. SDKv2 set the size back without showing the change.
  * The user config options are validated at plan time, e.g., their lengths and patterns.
  * The connection blocks, e.g., `grafana`, are read-only.
  * With `AIVEN_INCLUDE_SECRETS=false`, the read doesn't request secrets, which SDKv2 always did for this resource. The credentials, e.g., `service_password` and the password in `service_uri`, are redacted. The resource keeps the value of a secret user config option, e.g., `grafana_user_config.smtp_server.password`, that it set or read before, and doesn't detect a change made outside Terraform. The data source returns the redacted value.
  * A create that fails while waiting for the service, e.g., on a timeout, keeps the service in the state as tainted, and the next apply replaces it. To keep the service, check that it's running, run `terraform untaint` on the resource, and plan again.
  * With `AIVEN_INCLUDE_SECRETS=false`, the read doesn't request secrets and stores the redacted values.
  * Changing `aiven_kafka` field `default_acl` after the creation shows an in-place change that updates only the state, not the ACLs.
  * Removing the deprecated `aiven_kafka` field `karapace` shows an in-place change, which doesn't change the service. SDKv2 ignored the removal, so the first plan after the upgrade can show it too.
  * Remove the deprecated options the API spec no longer has: `additional_backup_regions` of `aiven_clickhouse`, `aiven_flink`, `aiven_kafka`, `aiven_kafka_connect` and `aiven_kafka_mirrormaker`, `pg_user_config.pg_qualstats`, `opensearch_user_config.opensearch.auth_failure_listeners.ip_rate_limiting`, `kafka_user_config.tiered_storage.local_cache` and `thanos_user_config.env`. A configuration that sets them fails validation, so remove them before upgrading.
  * Deprecate the options the API marks as deprecated: `grafana_user_config.alerting_enabled`, `grafana_user_config.dashboard_previews_enabled`, `grafana_user_config.dashboard_scenes_enabled` and `opensearch_user_config.max_index_count`.

### Fixed

- `aiven_kafka_schema` publishes a Protobuf field when a newline moves its declaration out of a `//` comment.
- Plugin Framework resources: an update that fails while waiting for the new state saves the updated values, instead of keeping the previous ones in the state, though the API applied the update.
- `aiven_pg_user`: an apply that changes `pg_allow_replication` waits for the API to report the new value, instead of failing when it briefly reports the previous one.
- `aiven_byoc_aws_provision`: a failed or timed-out create no longer taints the resource, whose replacement deleted the custom cloud environment. After a timeout, the next apply resumes waiting.
- Plugin Framework resources: a required string set to `""` is stored as `""`, instead of null, which failed the apply.

## [4.67.0] - 2026-11-27

### Action required

- `aiven_gcp_privatelink_connection_approval`: changing an approved connection's IP now returns an error instead of being silently ignored. Approval also fails for connections accepted by GCP without an IP recorded in Aiven. To resolve either case, recreate the consumer forwarding rule and use its new `psc_connection_id`.

### New

- `aiven_organization_user_list` data source field `users.state` (enum): The possible values are `active`, `deactivated` and `deleted`.
- `aiven_valkey_user` field `valkey_acl_databases`: Database ids the user can access. Requires Valkey 9.1 or later. Leave empty to grant all databases, or set the only item to `alldbs` to grant all databases or `resetdbs` to grant none.

### Improved

- `aiven_mysql_database`: creation is stricter. Two resources with the same name fail before the create, a create retried by the client no longer fails with 409, and a replacement waits until the old database is deleted.
- `aiven_gcp_privatelink_connection_approval`: migrate to the Plugin Framework. Existing state and import IDs remain supported. With `psc_connection_id = ""`, the first plan after upgrading may include an in-place update to Terraform state only. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide. `user_ip_address` must be a valid IPv4 address.
- `aiven_service_component` data source field `usage` (enum): add `node` and `shard`

### Fixed

- `aiven_kafka_topic`: only `config` values set in the configuration are sent to the API, as before the Plugin Framework migration. Values a pre-v4.55.2 provider left in the state, e.g. `flush_messages` as `9223372036854776000` or an empty `local_retention_ms`, no longer fail every apply ([#3082](https://github.com/aiven/terraform-provider-aiven/issues/3082)).
- `aiven_kafka_topic`: a topic deleted outside Terraform while the provider runs is removed from the state instead of failing the refresh of up to 100 topics, and a new topic with its name no longer fails with a false conflict. A topic that keeps retrying its read no longer delays reading the others.
- `aiven_gcp_privatelink_connection_approval`: retries no longer fail solely because the connection was already approved with the configured IP.
- Plugin Framework resources: a create that fails after the API call, e.g., while waiting, leaves the resource in the state as tainted instead of losing it.
- Plugin Framework resources: a pattern error on a sensitive field no longer shows the value, e.g., `aiven_service_integration_endpoint` field `datadog_user_config.datadog_api_key`.

### User configurations

- `aiven_grafana.grafana_user_config`
  * Added `auth_azuread.org_mapping`: Map Azure AD groups to Grafana organizations and roles.
  * Added `auth_azuread.skip_org_role_sync`: Stop automatically syncing user organizations and roles at sign-in.
  * Changed `grafana_version` (enum): add `13`
- `aiven_kafka.kafka_user_config`
  * Added `kafka.sasl_oauthbearer_allow_unverified_audience`: Accept tokens whatever their audience when `sasl_oauthbearer_expected_audience` is not set.
  * Added `kafka.sasl_oauthbearer_allow_unverified_issuer`: Accept tokens whatever their issuer when `sasl_oauthbearer_expected_issuer` is not set.
- `aiven_pg.pg_user_config`
  * Changed `pg_version` (enum): add `19`
- `aiven_service_integration.rsyslog_user_config`
  * Added `octet_counted_framing`: Per-service override for octet-counted framing (RFC 6587 section `3.4.1`).
- `aiven_service_integration_endpoint.rsyslog_user_config`
  * Added `octet_counted_framing`: Frame each log message with its length prefix (RFC 6587 section `3.4.1`) so multi-line records arrive whole at receivers that support it.
- `aiven_valkey.valkey_user_config`
  * Added `valkey_hotkeys_sampling_percentage`: Percentage of key accesses sampled for hot key detection.
  * Added `valkey_hotkeys_top_k`: Number of hottest keys to track and report with the HOTKEYS GET command.
  * Added `valkey_hotkeys_window_seconds`: Length of the hot key reporting window in seconds.
  * Added `valkey_modules_enabled`: Modules loaded by the service. `json` is available on all versions, `bloom` and `search` require Valkey 9 or later.

## [4.66.0] - 2026-11-12

- **IMPORTANT**: remove the v3 state upgraders of `aiven_service_integration` and `aiven_service_integration_endpoint`.
  When upgrading from v3, run `terraform apply -refresh-only` with v4.65.1 first, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
- **IMPORTANT**: the first plan after upgrading might show in-place updates to `aiven_service_integration`
  and `aiven_service_integration_endpoint` that remove a user config block, or blocks inside it. This happens when
  the configuration has no such block but the API returns one, e.g., a `datadog_user_config` removed from
  the configuration after the create, or the default `databases` of an empty `clickhouse_postgresql_user_config`, which
  SDKv2 kept in the state. Applying the plan is safe: the settings in Aiven, including secrets such as the Datadog
  API key, don't change. When these are the only changes, the provider updates only the state and doesn't call the API.
  To manage these settings in Terraform, add the block to the configuration instead, see [Plugin Framework
  migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration)
  in the upgrade guide.
- **IMPORTANT**: `aiven_service_integration` fails the plan when one side sets both an endpoint ID and a service name,
  e.g., `destination_endpoint_id` with `destination_service_name = ""`. Before upgrading, remove the service name from
  that side.
- **IMPORTANT**: `aiven_aws_vpc_peering_connection` resource and data source require a nonempty `aws_vpc_region`. Before
  upgrading, replace `""` with the connection's region from the state. Changing the region replaces the connection.
  Resource IDs don't change.
- **IMPORTANT**: `aiven_connection_pool`, `aiven_kafka_user`, `aiven_mysql_user`, `aiven_opensearch_user`,
  `aiven_pg_user`, `aiven_service_integration_endpoint`, `aiven_valkey_user` and the `aiven_service_list` data source
  request secrets with `include_secrets=true`, which needs a token with a [role that can read
  them](https://aiven.io/docs/tools/api/secret-redaction). Starting 1 March 2027, the API [redacts
  secrets](https://aiven.io/changelog/3bed4789-e2ec-410b-afc5-28029b994371) without this parameter. To read these
  resources without secrets, set the `AIVEN_INCLUDE_SECRETS` environment variable to `false`.
- Add resource identity to all resources migrated to the Plugin Framework, enabling identity-based `import` blocks
  on Terraform 1.12 or later. Import by ID and earlier Terraform versions remain supported.
- Change the Plugin Framework resources: when an update has nothing to send, e.g., only `timeouts` changed
  or an `aiven_kafka_topic` `config` block was removed, the provider skips the API call and doesn't wait for the resource state.
- Remove `aiven_dragonfly` resource and data source: reached end-of-life.
- Migrate `aiven_service_integration` and `aiven_service_integration_endpoint` resources and data sources to the Plugin
  Framework. Add `aiven_service_integration` fields `active`, `description`, `source_service_type`,
  `destination_service_type`, `source_endpoint_name` and `destination_endpoint_name`,
  and `aiven_service_integration_endpoint` field `endpoint_id`.
- Change `aiven_service_integration` and `aiven_service_integration_endpoint`: validate the user config, names
  and endpoint IDs at plan time. The plan fails when a user config block doesn't match `integration_type`
  or `endpoint_type`, and when a create omits the user config block of a type with required options, e.g.,
  `datadog_user_config`. After an import, the first plan adds the configured user config blocks, and applying it sends
  them to the API.
- Change `aiven_service_integration` and `aiven_service_integration_endpoint` data sources: also look up by ID, and fail
  when more than one integration or endpoint matches.
- Change `aiven_service_integration_endpoint`: an endpoint deleted outside Terraform is removed from the state.
  `external_postgresql.ssl_mode` no longer accepts `allow`, `disable` and `prefer`, which the API rejects. The read
  no longer fails on redacted credentials.
- Migrate `aiven_aws_vpc_peering_connection`, `aiven_azure_vpc_peering_connection` and `aiven_gcp_vpc_peering_connection`
  resources and data sources to the Plugin Framework, and add `create_time`. These
  and `aiven_transit_gateway_vpc_attachment` accept `project` and `project_vpc_id` as an alternative to `vpc_id`.
  Switching between the two for the same VPC doesn't recreate the connection.
- Change `aiven_aws_vpc_peering_connection`, `aiven_azure_vpc_peering_connection` and `aiven_gcp_vpc_peering_connection`:
  a created connection stays in the state when the readiness check fails, so it can be destroyed or replaced. A lookup
  that matches more than one connection fails instead of using the first match.
- Change `aiven_aws_vpc_peering_connection`, `aiven_azure_vpc_peering_connection`, `aiven_gcp_vpc_peering_connection`
  and `aiven_transit_gateway_vpc_attachment`: a `create_before_destroy` replacement with the same peer identifiers fails
  while the old connection exists; use destroy-before-create.
- Change `aiven_transit_gateway_vpc_attachment`: a create without `peer_region` fails when another connection to the same
  peer account and VPC exists; set `peer_region`.
- Fix `aiven_transit_gateway_vpc_attachment`: deleting and replacing an attachment imported for a cross-region
  AWS VPC peering. An update without CIDR changes no longer fails when the peer rejected or deleted the connection.
- Fix importing `aiven_azure_privatelink_connection_approval` when the service has a single Private Link connection.
- Change `aiven_grafana` field `grafana_user_config.grafana_version` (enum): add `12`
- Add `aiven_grafana` field `grafana_user_config.metrics_disable_total_stats`: Do not collect the `grafana_stat_total_*`
  and `grafana_stat_totals_*` metrics, which require periodic database queries
- Add `aiven_kafka_mirrormaker` field `kafka_mirrormaker_user_config.kafka_mirrormaker_version` (enum): , and newer. Kafka
  MirrorMaker major version.
- Add `aiven_mysql` field `mysql_user_config.mysql.collation_server` (enum): The default collation for databases created
  without one, which their new tables then inherit
- Add `aiven_mysql` field `mysql_user_config.mysql.event_scheduler` (enum): Whether the event scheduler runs the events
  created with CREATE EVENT
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_cache_size`: The size in bytes of the InnoDB FULLTEXT index
  cache for each table
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_sort_pll_degree`: The number of parallel threads used
  to tokenize and index text when building an InnoDB FULLTEXT index
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_total_cache_size`: The combined memory limit in bytes
  for InnoDB FULLTEXT index caches across all tables
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_sort_buffer_size`: The size in bytes of the sort buffer used
  when creating InnoDB indexes
- Add `aiven_mysql` field `mysql_user_config.mysql.schema_definition_cache`: The number of schema definition objects
  the data dictionary object cache can hold
- Add `aiven_mysql` field `mysql_user_config.mysql.tablespace_definition_cache`: The number of tablespace definition
  objects the data dictionary object cache can hold
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.search_cancel_after_time_interval`: Hard limit
  for search requests
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.search_default_search_timeout`: Soft timeout for search
  requests that don't set their own timeout

## [4.65.1] - 2026-10-30

- Fix `aiven_kafka_user` failing with `service type mismatch` on Aiven for Apache Kafka® Connect services since 4.65.0:
  the resource and data source accept `kafka_connect` services again

## [4.65.0] - 2026-10-21

- Add `aiven_service_list` datasource field `services.first_use_time`: Timestamp when the service was first used
  (ISO 8601), null if it has not been used yet.
- Change `aiven_account_team_project` field `team_type` (enum): add `application:access:connect`
- Change `aiven_organization_permission` resource field `permissions.permissions` (enum): add `application:access:connect`
- Change `aiven_project_user` field `member_type` (enum): add `application:access:connect`
- Add `aiven_kafka_connect_custom_plugin_file` resource.
- Add `aiven_flink_jar_application_version` field `file_sha256`: a flat mirror of `file_info.0.file_sha256` that drives
  replacement when the local jar changes. Replaces the internal `source_checksum` attribute, which was computed from
  the local file and consumed only by the provider's plan logic; existing state upgrades in place with no plan drift.

## [4.64.0] - 2026-10-12

- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_max_model_on_node`: Maximum number
  of ML models that can be deployed on a single ML node
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_model_auto_deploy_enable`: For externally
  hosted models only: automatically deploy a model on its first predict request instead of requiring an explicit deploy
  call first
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_model_auto_redeploy_enable`: Automatically
  redeploy deployed or partially deployed models after ML nodes rejoin the cluster, e.g
- Add `aiven_service_integration` field `datadog_user_config.datadog_pg_dbname`: Database the Datadog PostgreSQL check
  connects to
- Add `aiven_valkey` field `valkey_user_config.replicas`: Number of replicas per shard in the Valkey cluster. Only applies
  to cluster plans
- Add `aiven_valkey` field `valkey_user_config.shard_count`: Number of shards (primaries) in the Valkey cluster. Required
  for cluster plans
- Document `aiven_clickhouse_grant` behaviour on ClickHouse 25.7 and later: source privileges such as `S3` are deprecated
  aliases stored as `READ` and `WRITE`, so grant those directly to avoid a permanent destroy/recreate plan.
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_heartbeat_interval_ms`: The heartbeat interval given
  to the members of a consumer group using the consumer rebalance protocol
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_max_heartbeat_interval_ms`: The maximum heartbeat
  interval allowed for consumer group members using the consumer rebalance protocol
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_max_session_timeout_ms`: The maximum session timeout
  allowed for consumer group members using the consumer rebalance protocol
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_min_heartbeat_interval_ms`: The minimum heartbeat
  interval allowed for consumer group members using the consumer rebalance protocol
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_min_session_timeout_ms`: The minimum session timeout
  allowed for consumer group members using the consumer rebalance protocol
- Add `aiven_kafka` field `kafka_user_config.kafka.group_consumer_session_timeout_ms`: The timeout used to detect consumer
  group member failures when using the consumer rebalance protocol
- Change `aiven_kafka` field `kafka_user_config.kafka_version` (enum): add `4.3`
- Change `aiven_kafka` field `kafka_user_config.karapace_version` (enum): add `6.2.4`
- Add `aiven_kafka_connect` field `kafka_connect_user_config.custom_plugins`: Install custom plugins uploaded
  via the custom file service
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_max_dirty_pages_pct`: Percentage of dirty pages in the InnoDB
  buffer pool at which InnoDB starts flushing aggressively
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_max_purge_lag`: Number of outstanding transactions the InnoDB
  purge operation may fall behind by before INSERT, UPDATE and DELETE are delayed to let it catch up
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.knn_cache_item_expiry_enabled`: Enable or disable
  removing KNN graphs from the cache when they are idle
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.knn_cache_item_expiry_minutes`: If enabled, the amount
  of time in minutes a KNN graph can be idle in the cache before being evicted
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.knn_circuit_breaker_unset_percentage`: The native memory
  usage, as a percentage below the KNN memory circuit breaker limit, at which a tripped circuit breaker resets
- Change `aiven_opensearch` field `opensearch_user_config.opensearch_version` (enum): add `3.8`
- Change `aiven_pg` field `pg_user_config.variant` (enum): add `pg_lake`
- Change `aiven_service_integration` field `integration_type` (enum): add `pg_for_analytics_credentials`
- Remove `mysql_grants` field from the `aiven_kafka_user`, `aiven_opensearch_user`, `aiven_pg_user`,
  and `aiven_valkey_user` resources and data sources: it was added accidentally and had no effect.

## [4.63.0] - 2026-09-21

- Fix `aiven_organization_user` data source incorrectly inheriting the deprecation warning from the deprecated resource
  of the same name.
- Change `aiven_account_team_project` field `team_type` (enum): add `organization:groups:read`, `organization:users:read`, `role:project:manager`
- Change `aiven_kafka` field `kafka_user_config.karapace_version` (enum): add `6.2.1`, `6.2.2`
- Change `aiven_project_user` field `member_type` (enum): add `organization:groups:read`, `organization:users:read`, `role:project:manager`
- Change `aiven_service_integration` field `integration_type` (enum): add `alert_triage_kafka`
- Change `aiven_kafka` field `kafka_user_config.karapace_version` (enum): add `6.2.3`
- Add `aiven_kafka_user` resource field `mysql_grants`: MySQL grants for the service user. Changing this property forces
  recreation of the resource.
- Add `aiven_kafka_user` datasource field `mysql_grants`: MySQL grants for the service user.
- Add `aiven_mysql_user` resource field `mysql_grants`: MySQL grants for the service user. Changing this property forces
  recreation of the resource.
- Add `aiven_mysql_user` datasource field `mysql_grants`: MySQL grants for the service user.
- Add `aiven_opensearch_user` resource field `mysql_grants`: MySQL grants for the service user. Changing this property
  forces recreation of the resource.
- Add `aiven_opensearch_user` datasource field `mysql_grants`: MySQL grants for the service user.
- Add `aiven_pg_user` resource field `mysql_grants`: MySQL grants for the service user. Changing this property forces
  recreation of the resource.
- Add `aiven_pg_user` datasource field `mysql_grants`: MySQL grants for the service user.
- Add `aiven_service_integration_endpoint` field `opentelemetry_user_config.filter_measurements`: If set, only these
  measurements are sent to this endpoint; everything else is dropped for this destination only, leaving every other
  destination (other integrations, Prometheus, etc.) unaffected
- Add `aiven_service_integration_endpoint` field `opentelemetry_user_config.override_measurements`: Every metric belonging
  to a known service (mysql, postgresql, valkey -- which also covers redis, Valkey's predecessor -- opensearch, kafka)
  is exported here under a single bucket measurement per service -- e.g
- Add `aiven_valkey` field `valkey_user_config.valkey_active_defrag_ignore_bytes`: Minimum amount of fragmentation waste,
  in bytes, before active defragmentation starts
- Add `aiven_valkey` field `valkey_user_config.valkey_active_defrag_threshold_lower`: Minimum percentage of fragmentation
  before active defragmentation starts
- Add `aiven_valkey_user` resource field `mysql_grants`: MySQL grants for the service user. Changing this property forces
  recreation of the resource.
- Add `aiven_valkey_user` datasource field `mysql_grants`: MySQL grants for the service user.
- Change `aiven_service_integration` field `integration_type` (enum): add `postgresql_clickhouse_cdc`
- Change `aiven_kafka_topic` field `config.message_format_version` (enum): add `4.3-IV0`, `4.3`
- Change `aiven_organization_billing_group` field `payment_method.payment_method_type` (enum): remove
  `aws_subscription_v1`, `gcp_subscription_v1`
- Change `aiven_organization_billing_group_list` datasource field `billing_groups.payment_method.payment_method_type`
  (enum): remove `aws_subscription_v1`, `gcp_subscription_v1`
- Change `aiven_organization_payment_method_list` datasource field `payment_methods.payment_method_type` (enum): remove
  `aws_subscription_v1`, `gcp_subscription_v1`
- Add `aiven_service_plan_list` datasource field `service_plans.managed_cluster_plan`: True when the plan's topology
  is set via user config and its region price is per node.

## [4.62.0] - 2026-09-02

- Migrate `aiven_transit_gateway_vpc_attachment` resource and data source to the Plugin Framework. The
  `user_peer_network_cidrs` field is now optional, and `peer_region` can be set in the data source to choose between
  matching connections in different regions. Existing state and both region-less and region-qualified import IDs remain supported. End-to-end acceptance coverage
  currently covers AWS and GCP.
- Fix `aiven_valkey_user` intermittently storing an empty `password` in the state after a password reset.
- Change `aiven_account_team_project` field `team_type` (enum): add `organization:event_logs:read`
- Change `aiven_project_user` field `member_type` (enum): add `organization:event_logs:read`
- Migrate `aiven_mirrormaker_replication_flow` resource and data source to the Plugin Framework.
- Migrate `aiven_aws_org_vpc_peering_connection` resource and data source to the Plugin Framework.
- Migrate `aiven_azure_org_vpc_peering_connection` resource and data source to the Plugin Framework.
- Migrate `aiven_gcp_org_vpc_peering_connection` resource and data source to the Plugin Framework.
- Promote the AWS, Azure, and GCP organization VPC peering connection resources and data sources from beta.
- Change `aiven_mirrormaker_replication_flow`: set the default value of `sync_group_offsets_interval_seconds` to `1`
  to match the previous SDK resource and avoid state drift.
- Add `aiven_valkey` field `valkey_user_config.valkey_activedefrag`: Enable active memory defragmentation. When enabled,
  Valkey relocates objects off sparsely-used memory pages to reduce fragmentation and return memory to the operating system
- Change `aiven_account_team_project` field `team_type` (enum): add `project:ai_gateway_keys:read`,
  `project:ai_gateway_keys:write`, remove `organization:audit_logs:read`
- Add `aiven_kafka_user` field `password_encryption_type` (enum): The password hashing algorithm used for this PostgreSQL
  user, derived from the stored password hash
- Add `aiven_mysql_user` field `password_encryption_type` (enum): The password hashing algorithm used for this PostgreSQL
  user, derived from the stored password hash
- Add `aiven_opensearch_user` field `password_encryption_type` (enum): The password hashing algorithm used for this
  PostgreSQL user, derived from the stored password hash
- Add `aiven_pg` field `pg_user_config.pgbouncer.server_connect_timeout`: If connection and login don’t finish in this
  amount of time, the connection will be closed
- Add `aiven_pg` field `pg_user_config.pgbouncer.server_login_retry`: If login to the server failed, because of failure
  to connect or from authentication, the pooler waits this much before retrying to connect
- Add `aiven_pg_user` field `password_encryption_type` (enum): The password hashing algorithm used for this PostgreSQL
  user, derived from the stored password hash
- Change `aiven_project_user` field `member_type` (enum): add `project:ai_gateway_keys:read`,
  `project:ai_gateway_keys:write`, remove `organization:audit_logs:read`
- Add `aiven_service_integration_endpoint` field `opentelemetry_user_config.encoding_type` (enum): Encoding used
  for exported metrics
- Add `aiven_valkey_user` field `password_encryption_type` (enum): The password hashing algorithm used for this PostgreSQL
  user, derived from the stored password hash
- Migrate `aiven_flink_jar_application` resource to the Plugin Framework.
- Change `aiven_account_team_project` field `team_type` (enum): add `project:event_logs:read`, `role:project:read`
- Add `aiven_mysql` field `mysql_user_config.mysql.max_connections`: The maximum permitted number of simultaneous client connections
- Add `aiven_mysql` field `mysql_user_config.mysql.max_user_connections`: The maximum number of simultaneous connections
  permitted to any single user account
- Add `aiven_pg` field `pg_user_config.pg.pg_stat_plans__dot__track` (enum): Controls which statements' plans are tracked.
  Specify top to track top-level statements (those issued directly by clients), all to also track nested statements (such
  as statements invoked within functions), or none to disable plan tracking
- Add `aiven_pg` field `pg_user_config.pg_stat_plans_enable`: Enable the pg_stat_plans extension. Changing this parameter
  causes a service restart
- Change `aiven_project_user` field `member_type` (enum): add `project:event_logs:read`, `role:project:read`
- Add `aiven_aws_privatelink` field `supported_regions`: List of AWS regions to allow cross-region privatelink connections from.
- Add `aiven_kafka` field `kafka_user_config.karapace_version`: Pin a specific installed Karapace version on this service.
  Leave null/unset to auto-follow the newest installed version.
- Add `aiven_kafka` field `kafka_user_config.schema_registry_config.sasl_oauthbearer_authentication_enabled`: If enabled,
  the Schema Registry validates OAuth2/OIDC JWT bearer tokens on incoming requests
- Add `aiven_kafka` field `kafka_user_config.schema_registry_config.sasl_oauthbearer_authorization_enabled`: If enabled,
  the Schema Registry enforces role-based authorization derived from the JWT roles claim
- Add `aiven_kafka` field `kafka_user_config.schema_registry_config.sasl_oauthbearer_method_roles`: Mapping of HTTP
  methods to the list of roles allowed to perform them on the Schema Registry
- Add `aiven_kafka` field `kafka_user_config.schema_registry_config.sasl_oauthbearer_roles_claim_path`: JSON path used
  to extract the roles claim from the JWT for Schema Registry authorization
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_connector_access_control_enabled`: When
  set to true, the setting allows admins to control access and permissions to the connector API using backend_roles
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_trusted_connector_endpoints_regex`: Adds
  the trusted endpoints to the cluster settings
- Add `aiven_service_integration` field `datadog_user_config.datadog_function_metrics_enabled`: Enable collection
  of PL/pgSQL function metrics from pg_stat_user_functions
- Add `aiven_service_integration` field `datadog_user_config.datadog_pg_relations`: Relations to collect PostgreSQL
  relation metrics for, such as table size, index statistics, row counts, vacuum ages and locks
- Change `aiven_kafka` field `kafka_user_config.schema_registry_config.sasl_oauthbearer_method_roles`: type ~~`map`~~ → `string`
- Migrate `aiven_flink_jar_application_deployment` resource to the Plugin Framework.
- Change `aiven_flink_jar_application_deployment`: omitting `restart_enabled` uses the API default (`true`) on create.
  Existing state is preserved, including SDKv2 resources that stored `false` when the field was omitted.
- Migrate `aiven_flink_jar_application_version` resource to the Plugin Framework.
- Change `aiven_flink_jar_application_version`: pointing `source` at a different path with the same file contents
  no longer hides the diff; it updates state in place without replacing the version.

## [4.61.0] - 2026-07-30

- Migrate `aiven_kafka_acl` resource and data source to the Plugin Framework.
- Fix `aiven_kafka_user`, `aiven_mysql_user`, `aiven_pg_user` and `aiven_opensearch_user` intermittently storing an empty
  `password` in the state after a password reset.
- Migrate `aiven_organization_user_group` resource and data source to the Plugin Framework.
- Change `aiven_organization_user_group`: `name` and `description` can now be updated in place instead of forcing resource recreation.
- Migrate `aiven_gcp_privatelink` resource and data source to the Plugin Framework.
- Deprecate the `message` attribute of the `aiven_gcp_privatelink` resource and data source. Existing state values
  are retained, but the attribute is no longer populated.
- Migrate `aiven_kafka_native_acl` resource to the Plugin Framework.
- Migrate `aiven_kafka_user` resource and data source to the Plugin Framework.
- Migrate `aiven_valkey_user` resource and data source to the Plugin Framework.
- Fix `aiven_kafka_topic` showing persistent configuration changes when `config` values match the API defaults.
- Migrate `aiven_organization_vpc` resource and data source to the Plugin Framework and mark them as no longer beta.
- Migrate `aiven_aws_privatelink` resource and data source to the Plugin Framework.
- Migrate `aiven_azure_privatelink` resource and data source to the Plugin Framework.
- Add `aiven_grafana` field `grafana_user_config.grafana_version` (enum): , and newer. Grafana major version.
- Add `aiven_kafka_connect` field `kafka_connect_user_config.preferred_zones`: List of preferred zone IDs for service node placement
- Add `aiven_kafka_mirrormaker` field `kafka_mirrormaker_user_config.preferred_zones`: List of preferred zone
  IDs for service node placement
- Add `aiven_mysql` field `mysql_user_config.mysql.automatic_sp_privileges`: When enabled, the server automatically grants
  the EXECUTE and ALTER ROUTINE privileges to the creator of a stored routine and drops them when the routine is dropped.
- Add `aiven_mysql` field `mysql_user_config.mysql.end_markers_in_json`: Whether optimizer JSON output such as EXPLAIN
  FORMAT=JSON adds end markers that repeat a structure's key near its closing bracket, making large JSON structures easier to read.
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_optimize_fulltext_only`: When enabled, OPTIMIZE TABLE on InnoDB
  tables only updates the FULLTEXT index instead of rebuilding the table
- Add `aiven_mysql` field `mysql_user_config.mysql.windowing_use_high_precision`: Whether window functions are computed
  to high precision
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_enable_stopword`: Whether stopword processing is applied when
  creating or rebuilding an InnoDB FULLTEXT index
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_max_token_size`: Maximum length of words that are stored
  in an InnoDB FULLTEXT index
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_num_word_optimize`: Number of words processed during each
  OPTIMIZE TABLE operation on an InnoDB FULLTEXT index
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_result_cache_limit`: Maximum memory in bytes used per query
  for the InnoDB FULLTEXT search query result cache
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_ft_user_stopword_table`: This option is used to specify your
  own InnoDB FULLTEXT index stopword list for specific InnoDB tables
- Fix `aiven_pg_database`: paginate the service database list so services with more than one page of databases are read
  and looked up correctly.
- Add `aiven_mysql` field `mysql_user_config.mysql.div_precision_increment`: Number of digits by which to increase
  the scale of the result of division operations performed with the / operator
- Add `aiven_mysql` field `mysql_user_config.mysql.eq_range_index_dive_limit`: The number of equality ranges in a query
  at or above which the optimizer switches from index dives to index statistics when estimating the number of qualifying rows
- Add `aiven_mysql` field `mysql_user_config.mysql.max_execution_time`: Execution timeout in milliseconds for read-only
  top-level SELECT statements
- Add `aiven_mysql` field `mysql_user_config.mysql.max_seeks_for_key`: Limit on the assumed maximum number of index seeks
  when looking up rows based on a key
- Add `aiven_mysql` field `mysql_user_config.mysql.optimizer_prune_level`: Controls the heuristics applied during query
  optimization to prune less-promising partial plans from the optimizer search space
- Add `aiven_mysql` field `mysql_user_config.mysql.optimizer_search_depth`: Maximum depth of search performed by the query
  optimizer when choosing a join order
- Add `aiven_mysql` field `mysql_user_config.mysql.optimizer_switch`: Comma-separated list of optimizer flag assignments
  in the form flag=on|off|default, or the single value `default` to reset all flags
- Change `aiven_valkey` field `valkey_user_config.valkey_version` (enum): add `9.1`
- Change `aiven_service_integration` field `integration_type` (enum): add `opentelemetry`
- Change `aiven_service_integration_endpoint` field `endpoint_type` (enum): add `opentelemetry`
- Add `aiven_service_integration_endpoint` field `opentelemetry_user_config`: Opentelemetry user configurable settings.
  **Warning:** There's no way to reset advanced configuration options to default
- Change `aiven_clickhouse` field `clickhouse_user_config.clickhouse_version` (enum): add `26.3`

## [4.60.0] - 2026-07-02

- Add `aiven_kafka` field `kafka_user_config.kafka_diskless.auto_diskless_topic_regexes`: The regexes of topics to auto
  enable diskless
- Change `aiven_opensearch` field `opensearch_user_config.opensearch_version` (enum): add `3.6`
- Add `aiven_kafka` field `kafka_user_config.kafka_connect_secret_providers.azure`: Azure KeyVault secret provider configuration
- Add `aiven_kafka_connect` field `kafka_connect_user_config.secret_providers.azure`: Azure KeyVault secret provider configuration
- Add `aiven_kafka` field `kafka_user_config.preferred_zones`: List of preferred zone IDs for service node placement.
  Nodes will be placed in these zones when available
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.consumer_fetch_max_wait_ms`:
  The maximum amount of time the server will block before answering the fetch request if there isn't sufficient data
  to immediately satisfy `consumer_fetch_min_bytes`

## [4.59.0] - 2026-06-22

- Add `aiven_kafka_schema` field `references`: Schema references to other registered subjects.
- Change `aiven_kafka_topic`: migrated to Terraform Plugin Framework, see [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration)
  in the upgrade guide. Recommended: upgrade state via v4.58.0 or re-import if coming from v3.
- Change `aiven_kafka_topic`: empty strings are no longer accepted for `topic_description` and `owner_user_group_id`; omit
  the attribute or use `null` to leave it unset.
- Add `aiven_kafka` field `kafka_user_config.kafka.group_coordinator_rebalance_protocols` (enum): The enabled consumer
  group rebalance protocols
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_delivery_count_limit`: The maximum delivery attempts
  for a share-group record
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_heartbeat_interval_ms`: The heartbeat interval used
  by share group members
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_max_groups`: The maximum number of share groups allowed on the broker.
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_max_heartbeat_interval_ms`: The maximum heartbeat interval
  allowed for share group members
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_max_record_lock_duration_ms`: The maximum record lock
  duration allowed for share groups
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_max_session_timeout_ms`: The maximum session timeout
  allowed for share group members
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_max_size`: The maximum number of members allowed in a share group
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_min_heartbeat_interval_ms`: The minimum heartbeat interval
  allowed for share group members
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_min_record_lock_duration_ms`: The minimum record lock
  duration allowed for share groups
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_min_session_timeout_ms`: The minimum session timeout
  allowed for share group members
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_partition_max_record_locks`: The maximum number of record
  locks allowed per share group partition
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_record_lock_duration_ms`: The duration for which a fetched
  share-group record is locked
- Add `aiven_kafka` field `kafka_user_config.kafka.group_share_session_timeout_ms`: The timeout used to detect share group
  member failures
- Add `aiven_mysql` field `mysql_user_config.mysql.relay_log_space_limit`: The maximum amount of space in bytes
  to use for all relay logs while replicating from an external migration source
- Change `aiven_account_team_project` field `team_type` (enum): add `organization:sustainability:read`
- Add `aiven_kafka` field `kafka_user_config.kafka.audit_log`: Enable Kafka audit logging by providing this object.
  Removing it disables the feature
- Change `aiven_kafka` field `kafka_user_config.kafka_version` (enum): add `4.2`
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_adaptive_hash_index`: Whether InnoDB adaptive hash indexing is enabled
- Add `aiven_mysql` field `mysql_user_config.mysql.innodb_io_capacity`: The number of I/O operations per second (IOPS)
  available to InnoDB background tasks, such as flushing pages from the buffer pool and merging data from the change buffer
- Add `aiven_opensearch` field `opensearch_user_config.azure_migration.max_restore_bytes_per_sec`: Throttles the restore
  rate per node
- Add `aiven_opensearch` field `opensearch_user_config.azure_migration.max_snapshot_bytes_per_sec`: Throttles the snapshot
  rate per node
- Add `aiven_opensearch` field `opensearch_user_config.gcs_migration.max_restore_bytes_per_sec`: Throttles the restore
  rate per node
- Add `aiven_opensearch` field `opensearch_user_config.gcs_migration.max_snapshot_bytes_per_sec`: Throttles the snapshot
  rate per node
- Add `aiven_opensearch` field `opensearch_user_config.s3_migration.max_restore_bytes_per_sec`: Throttles the restore rate per node
- Add `aiven_opensearch` field `opensearch_user_config.s3_migration.max_snapshot_bytes_per_sec`: Throttles the snapshot
  rate per node
- Change `aiven_project_user` field `member_type` (enum): add `organization:sustainability:read`
- Add `aiven_service_integration` field `rsyslog_user_config`: Rsyslog user configurable settings. **Warning:**
  There's no way to reset advanced configuration options to default
- Add `aiven_service_integration_endpoint` field `rsyslog_user_config.escape_newlines`: When true, embedded newlines
  in a log message are escaped so a multi-line record (e.g

## [4.58.0] - 2026-06-11

- Fix: timeouts block values are now properly supported for resources implemented with the Plugin Framework
- Deprecate `aiven_project` resource fields `estimated_balance` and `available_credits`, they are no longer populated on the resource. Use the `aiven_project` data source
  to read them.
- Promote `aiven_organization_billing_group` resource and data source, and `aiven_organization_billing_group_list` data
  source to general availability.
- Deprecate `aiven_billing_group` resource and data source: use `aiven_organization_billing_group` instead.
- Add `aiven_mysql` field `mysql_user_config.mysql.performance_schema_events_statements_history_size`: The number of rows
  per thread in the events_statements_history table
- Add `aiven_cmk_accessor_aws` datasource: Gets the AWS CMK accessor for an Aiven project.
- Add `aiven_cmk_accessor_azure` datasource: Gets the Azure CMK accessor for an Aiven project.
- Add `aiven_cmk_accessor_gcp` datasource: Gets the GCP CMK accessor for an Aiven project.
- Add `aiven_cmk_accessor_oci` datasource: Gets the OCI CMK accessor for an Aiven project.
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.consumer_fetch_max_bytes`:
  The maximum amount of data the server should return for a fetch request.
- Add `aiven_service_integration` field
  `kafka_mirrormaker_user_config.kafka_mirrormaker.consumer_max_partition_fetch_bytes`: The maximum amount of data
  per partition the server will return.
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.consumer_receive_buffer_bytes`:
  The size of the TCP receive buffer (SO_RCVBUF) to use when reading data
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.consumer_request_timeout_ms`:
  The maximum time the client will wait for a response to a request
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.producer_request_timeout_ms`:
  The maximum time the client will wait for a response to a request
- Add `aiven_service_integration` field `kafka_mirrormaker_user_config.kafka_mirrormaker.producer_send_buffer_bytes`:
  The size of the TCP send buffer (SO_SNDBUF) to use when sending data
- Change `aiven_service_integration_endpoint` field `datadog_user_config.site` (enum): add `us2.ddog-gov.com`
- Change `aiven_organization_address`: no longer beta
- Change `aiven_organization_payment_method_list` datasource: no longer beta
- Fix `aiven_byoc_aws_provision`: when provisioning a new cloud, the resource will now wait for the custom cloud
  environment to be `active` before it can be used by service resources. Also when destroying the provisioned custom
  cloud, it will free its managed cloud resources before the IAM role is destroyed.
- Remove field `custom_cloud_names` from `aiven_byoc_aws_entity` resource and add it to `aiven_byoc_aws_provision`:
  the field is only populated after the custom cloud is provisioned.
- Remove field `aws_iam_role_arn` from `aiven_byoc_aws_entity` resource: it is not used by this resource, and instead
  it is a required input for provisioning the custom cloud environment.
- Remove fields `errors`, `state`, `update_time` from `aiven_byoc_aws_entity` resource: they are not useful when only
  defining the BYOC entity, and would unnecessarily invalidate the resource's state on every update, causing a cascade
  of unrelated updates to dependent BYOC resources.

## [4.57.0] - 2026-05-19

- Add `aiven_upgrade_step` resource: manages Upgrade Pipeline steps between source and destination services.
- Add `aiven_clickhouse` field `clickhouse_user_config.private_access.clickhouse_arrowflight`: Allow clients to connect
  to clickhouse_arrowflight with a DNS name that always resolves to the service's private IP addresses
- Add `aiven_clickhouse` field `clickhouse_user_config.privatelink_access.clickhouse_arrowflight`: Enable clickhouse_arrowflight.
- Add `aiven_clickhouse` field `clickhouse_user_config.public_access.clickhouse_arrowflight`: Allow clients to connect
  to clickhouse_arrowflight from the public internet for service nodes that are in a project VPC or another type
  of private network.
- Change `aiven_service_integration_endpoint` field `external_elasticsearch_logs_user_config.url`: sensitive ~~`false`~~
  → `true`
- Change `aiven_service_integration_endpoint` field `external_opensearch_logs_user_config.url`: sensitive ~~`false`~~ → `true`
- Migrate `aiven_project_vpc` resource and data source to the Plugin Framework. Adds `project_vpc_id` as a
  computed attribute on the resource and deprecates the data source's `vpc_id` in favour of `(project, project_vpc_id)`.
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.auto_offset_reset_by_duration_ms`: When
  set to a non-zero value and there are no committed offsets, the consumer starts from the offset corresponding to (now - auto_offset_reset_by_duration_ms)
- Change `aiven_cmk` resource field `cmk_provider` (enum): add `azure`
- Migrate `aiven_kafka_schema_registry_acl` resource and data source to the Plugin Framework.

## [4.56.0] - 2026-05-07

- Add `cmk_id` field to all service resources: associates a [Customer Managed
  Key](https://aiven.io/docs/platform/howto/bring-your-own-key) with the service. Set the field to the all-zero UUID
  `00000000-0000-0000-0000-000000000000` to detach an existing key; removing the attribute from configuration
  is intentionally not enough to trigger a reset.
- Remove user configuration options for Cassandra, InfluxDB, AlloyDB Omni, M3DB, and M3Aggregator, as these services have
  reached EOL.
- Remove `aiven_cassandra` and `aiven_cassandra_user` resources: Cassandra service reached end-of-life on [January 7,
  2024](https://aiven.io/cassandra), and is no longer supported.
- Remove `aiven_redis` and `aiven_redis_user` resources and data sources: reached end-of-life.
- Change `aiven_byoc_aws_entity` fields `cloud_provider`, `cloud_region`, `deployment_model`, and `reserved_cidr` to force
  resource replacement when changed. The Aiven API cannot change these fields in place because each is coupled
  to customer-side AWS infrastructure.
- Add `aiven_clickhouse` field `clickhouse_user_config.server_settings`: ClickHouse server settings, which can be found
  in the `system.server_settings` table
- Add `aiven_kafka` field `kafka_user_config.kafka_connect_config.prefer_ipv6_address_enable`: When enabled, connectors
  will automatically resolve IPv6 addresses from external server names configured with dual-stack
- Add `aiven_kafka` field `kafka_user_config.kafka_connect_secret_providers.vault.server_pem`: PEM encoded certificate
  of the Vault server
- Add `aiven_kafka_connect` field `kafka_connect_user_config.kafka_connect.prefer_ipv6_address_enable`: When enabled,
  connectors will automatically resolve IPv6 addresses from external server names configured with dual-stack
- Add `aiven_kafka_connect` field `kafka_connect_user_config.secret_providers.vault.server_pem`: PEM encoded certificate
  of the Vault server
- Change `aiven_service_integration` field `integration_type` (enum): remove `cassandra_cross_service_cluster`
- Mark `env.secrets` field as sensitive in user config schemas for `kafka` and `kafka_connect` resources
- Add `aiven_clickhouse` field `clickhouse_user_config.session_settings`: ClickHouse session settings, which can be found
  in the `system.settings` table
- Change `aiven_mysql` field `mysql_user_config.mysql_version` (enum): add `8.4`
- Fix plugin-framework adapter decoding map attributes as objects
- Change `aiven_byoc_aws_entity` resource field `deployment_model` (enum): add `hipaa`, `pci_dss`
- Change `aiven_service_integration` field `integration_type` (enum): add `datahub_metadata_ingestion`

## [4.55.2] - 2026-04-22

- Revert `v4.55.1` due to JSON int64 overflow problems in SDKv2
- Add `aiven_byoc_aws_provision` resource for provisioning BYOC custom cloud environments on AWS

## [4.55.1] - 2026-04-21

- Change `aiven_kafka_topic` field `config.message_timestamp_after_max_ms` type to integer
- Change `aiven_kafka_topic` field `config.message_timestamp_before_max_ms` type to integer

## [4.55.0] - 2026-04-21

- Migrate `aiven_kafka_topic` resource and data source to the generated Go client
- Add `aiven_organization_application_user` field `create_time`: Time this application user was created.
- Add `aiven_kafka_topic` field `config.message_timestamp_after_max_ms`: The maximum difference allowed between
  the timestamp when a broker receives a message and the timestamp specified in the message. Applies only for messages
  with timestamps later than the broker's timestamp.
- Add `aiven_kafka_topic` field `config.message_timestamp_before_max_ms`: The maximum difference allowed between
  the timestamp when a broker receives a message and the timestamp specified in the message. Applies only for messages
  with timestamps earlier than the broker's timestamp.
- Add `aiven_byoc_permissions` resource: Which accounts and projects can use a BYOC custom cloud environment to deploy services.

## [4.54.0] - 2026-04-09

- Remove deprecated `aiven_m3aggregator`, `aiven_m3db`, and `aiven_m3db_user` resources and data sources: the M3 service
  is no longer supported by the API.
- Remove deprecated `aiven_influxdb`, `aiven_influxdb_database`, and `aiven_influxdb_user` resources and data sources:
  the InfluxDB service is no longer supported by the API.
- Remove deprecated `aiven_alloydbomni`, `aiven_alloydbomni_database`, and `aiven_alloydbomni_user` resources and data
  sources: the AlloyDB Omni service is no longer supported by the API.
- Change `aiven_account_team_project` field `team_type` (enum): add `service:metrics:read`
- Change `aiven_project_user` field `member_type` (enum): add `service:metrics:read`
- Migrate `aiven_opensearch_user` to the Plugin Framework
- Migrate `aiven_opensearch_security_plugin_config` to the Plugin Framework
- Change `aiven_clickhouse` field `clickhouse_user_config.clickhouse_version` (enum): add `25.8`
- Add `aiven_pg` field `pg_user_config.pg.synchronous_commit` (enum): Sets the current transaction's synchronization
  level. The default is `off`
- Change `aiven_service_integration` field `clickhouse_kafka_user_config.tables.handle_error_mode` (enum): add `dead_letter_queue`
- Change `aiven_service_integration` field `integration_type` (enum): add `service_composition`, remove `m3aggregator`, `m3coordinator`
- Add `aiven_service_plan` datasource field `primary_count`: Number of primary nodes in this Valkey cluster service plan.
- Change `aiven_service_integration` field `integration_type` (enum): add `thanos_object_storage`
- Change `aiven_service_integration_endpoint` field `endpoint_type` (enum): add `external_object_storage_config`
- Migrate `aiven_connection_pool` to the Plugin Framework
- Change `aiven_kafka` field `kafka_user_config.backup_interval_hours` (enum): add `12`, `24`, `3`, `4`, `6`, `8`
- Change `aiven_pg` field `pg_user_config.backup_interval_hours` (enum): add `12`, `24`, `3`, `4`, `6`, `8`
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.materialized_view`: Optional materialized
  view that persists data from the Kafka engine table into a MergeTree-family table
- Add `aiven_service_integration_endpoint` field `external_object_storage_config_user_config`: ExternalObjectStorageConfig
  user configurable settings

## [4.53.0] - 2026-03-16

- Migrate `aiven_clickhouse_user` to the Plugin Framework
- Migrate `aiven_static_ip` to the Plugin Framework
- Add `aiven_static_ip` field `termination_protection`: API-level protection against deletion.
- Add `aiven_byoc_aws_entity` resource: creates and manages a BYOC custom cloud environment on AWS.
- Remove `WriteOnly` fields from data sources, as these fields are not retrievable via the API.
- Change `aiven_account_team_project` field `team_type` (enum): add `role:project:admin`
- Add `aiven_clickhouse` field `clickhouse_user_config.clickhouse_version` (enum): , and newer. ClickHouse major version.
- Add `aiven_clickhouse` field `clickhouse_user_config.tiered_storage_move_factor`: The percentage of free disk space
  required on local storage before data is moved to object storage
- Add `aiven_kafka` field `kafka_user_config.enable_ipv6`: Register AAAA DNS records for the service, and allow IPv6
  packets to service ports.
- Add `aiven_kafka` field `kafka_user_config.gcp_auth_allowed_urls`: Allow-list of HTTPS URLs used to validate
  GCP credential_source requests for Kafka Connect.
- Add `aiven_kafka_connect` field `kafka_connect_user_config.gcp_auth_allowed_urls`: Allow-list of HTTPS URLs used
  to validate GCP credential_source requests for Kafka Connect.
- Add `aiven_opensearch` field `opensearch_user_config.opensearch_dashboards.session_keepalive`: Determines whether
  the session TTL resets (is “kept alive”) on each user activity
- Add `aiven_opensearch` field `opensearch_user_config.opensearch_dashboards.session_ttl`: Defines the time-to-live (TTL)
  for user sessions
- Remove `aiven_organization_billing_group` field `currency` (enum): Acceptable currencies for a billing group.
  The possible values are `AUD`, `CAD`, `CHF`, `DKK`, `EUR`, `GBP`, `JPY`, `NOK`, `NZD`, `SEK`, `SGD` and `USD`
- Change `aiven_project_user` field `member_type` (enum): add `role:project:admin`
- Change `aiven_service_integration_endpoint` field `datadog_user_config.site` (enum): add `ap2.datadoghq.com`
- Change `aiven_cassandra` resource field `cassandra_user_config`: deprecate: This property is deprecated
- Add `aiven_kafka` field `kafka_user_config.inkless`: Inkless configuration values
- Add `aiven_mysql` field `mysql_user_config.mysql.lower_case_table_names` (enum): Sets how table and database names
  are stored and compared
- Add `aiven_pg` field `pg_user_config.switchover_windows`
- Add `aiven_service_integration` field `metrics_user_config.source_mysql.telegraf.gather_replica_status`: Gather metrics
  from SHOW REPLICA STATUS command output.
- Add `aiven_service_integration` field `prometheus_user_config.source_mysql.telegraf.gather_replica_status`: Gather
  metrics from SHOW REPLICA STATUS command output.
- Add `aiven_valkey` field `valkey_user_config.valkey_version` (enum): , and newer. Valkey major version.
- Add `aiven_kafka` field `kafka_user_config.kafka_connect_secret_providers.env`: ENV secret provider configuration
- Add `aiven_kafka_connect` field `kafka_connect_user_config.secret_providers.env`: ENV secret provider configuration
- Change `aiven_valkey` field `valkey_user_config.valkey_version` (enum): add `9.0`

## [4.52.0] - 2026-02-26

- Migrate `aiven_clickhouse_database` to the Plugin Framework
- Add `aiven_kafka_topic_list` data source: lists all Kafka topics for a service
- Migrate `aiven_flink_application` to the Plugin Framework
- Add `aiven_organization_payment_method_list` data source: lists payment methods for an organization (beta)
- Remove docs for `aiven_alloydbomni`, `aiven_alloydbomni_database`, and `aiven_alloydbomni_user` resources: The AlloyDB
  Omni service has reached end of life.
- Migrate `aiven_flink_application_deployment` to the Plugin Framework

## [4.51.0] - 2026-02-17

- Remove docs for `aiven_cassandra` and `aiven_cassandra_user` resources: The Cassandra service has reached end of life.
- Change `aiven_gcp_privatelink_connection_approval`: allow selecting which connection to approve via `psc_connection_id`
  when multiple PSC connections exist for the same service
- Add `aiven_cmk` resource: Creates and manages [customer managed
  keys](https://aiven.io/docs/platform/howto/bring-your-own-key) (CMKs) for encrypting service data.
- Migrate `aiven_clickhouse_database` to the Plugin Framework
- Change `aiven_clickhouse_database`: deprecate `termination_protection` field. Instead, use [prevent_destroy](https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion)
- Fix `aiven_kafka_topic`: handle `retention_bytes = -1` for infinite retention
- Fix `aiven_mysql_user`: `password_wo` now properly updates password when creating the resource
- Add `privatelink_connection_id` to the `components` attribute on all service resources and data sources
- Add `privatelink_connection_id` to `aiven_service_component` data source: enables filtering by privatelink connection ID
- Change `aiven_valkey_user`: ACL fields (`valkey_acl_categories`, `valkey_acl_commands`, `valkey_acl_keys`,
  `valkey_acl_channels`) can now be updated in-place without forcing resource recreation
- Fix service `cloud_name`: was incorrectly sent as an empty string when not set
- The service `disk_space` field is no longer deprecated. It can be used when the plan disk size is "unknown", in which
  case `additional_disk_space` cannot be used.
- Change `aiven_opensearch` field `opensearch_user_config.opensearch_version` (enum): add `3.3`
- Change `aiven_billing_group`: `parent_id` is required
- Refactor `aiven_organization_billing_group`: regenerated using the latest schema
- Refactor `aiven_organization_billing_group_list`: regenerated using the latest schema

## [4.50.0] - 2026-01-27

- Fix `aiven_billing_group`: fixed billing group compatibility issue
- Migrate `aiven_pg_database` to the Plugin Framework
- Change `aiven_pg_database`: deprecate `termination_protection` field. Instead, use [prevent_destroy](https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion)
- Fix `aiven_kafka_schema`: handle 403 Forbidden error when Schema Registry is disabled by verifying service state
- Fix `aiven_kafka_schema_configuration`: handle 403 Forbidden error when Schema Registry is disabled by verifying service state
- Change all service types to use generated client: `aiven_alloydbomni`, `aiven_cassandra`, `aiven_clickhouse`,
  `aiven_dragonfly`, `aiven_flink`, `aiven_grafana`, `aiven_kafka`, `aiven_kafka_connect`, `aiven_kafka_mirrormaker`,
  `aiven_m3aggregator`, `aiven_mysql`, `aiven_opensearch`, `aiven_pg`, `aiven_thanos`, `aiven_valkey`
- Add `aiven_kafka` field `kafka_user_config.backup_interval_hours`: Interval in hours between automatic backups. Minimum
  value is 3 hours
- Add `aiven_kafka` field `kafka_user_config.backup_retention_days`: Number of days to retain automatic backups. Backups
  older than this value will be automatically deleted
- Change `aiven_kafka` field `kafka_user_config.kafka_diskless.enabled`: force new ~~`true`~~ → `false`
- Add `aiven_pg` field `pg_user_config.backup_interval_hours`: Interval in hours between automatic backups. Minimum value is 3 hours
- Add `aiven_pg` field `pg_user_config.backup_retention_days`: Number of days to retain automatic backups. Backups older
  than this value will be automatically deleted
- Add `follower_fetching_enabled` field to `aiven_mirrormaker_replication_flow`: Assigns a Rack ID based on the availability-zone to enable follower fetching and rack awareness per replication flow

## [4.49.0] - 2026-01-08

- Add `aiven_service_list` data source: list all services in a project
- Fix `aiven_kafka_topic`: retry 404 errors from `KafkaTopicListV2` endpoint
- Fix services: previously, if `ServiceGet` returned an error, the update could have been skipped
- Change `aiven_kafka_connector` resource: migrate to use generated client
- Migrate `aiven_organizational_unit` to the Plugin Framework
- Migrate `aiven_mysql_database` to the Plugin Framework
- Migrate `aiven_mysql_user` to the Plugin Framework
- Fix `aiven_mysql_user`: writing to the `password_wo` field now properly updates the MySQL user's password in Aiven
- Added field `kafka_ssl_ca` to `aiven_service_component` data source
- Change `aiven_organization_project` to validate that the `base_port` value is between `10000` and `30000`.
- Deprecated `termination_protection` for `aiven_mysql_database`.
  Use [`prevent_destroy`](https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion) instead.
- Add `aiven_mysql` field `mysql_user_config.migration.reestablish_replication`: Skip dump-restore part and start replication
- Fix resources not properly removing from state when deleted externally or when delete fails with transient API errors:
  `aiven_account_authentication`, `aiven_account_team_project`, `aiven_azure_privatelink`,
  `aiven_azure_privatelink_connection_approval`, `aiven_flink_application_deployment`, `aiven_flink_application_version`,
  `aiven_gcp_privatelink`, `aiven_gcp_privatelink_connection_approval`, `aiven_kafka_connector`, `aiven_kafka_native_acl`, `aiven_organization_vpc`

## [4.48.0] - 2025-12-11

- Add `aiven_organization_user_group_member_list` datasource: List members of a user group
- Add service user resources fields `password_wo` and `password_wo_version`: support for write-only passwords to manage
  them securely without storing them in state for `aiven_kafka_user`, `aiven_mysql_user`, `aiven_opensearch_user`,
  `aiven_pg_user`, `aiven_valkey_user`
- Change service user resources and data sources: migrate to use generated client: `aiven_cassandra_user`,
  `aiven_influxdb_user`, `aiven_kafka_user`, `aiven_m3db_user`, `aiven_mysql_user`, `aiven_opensearch_user`,
  `aiven_pg_user`, `aiven_redis_user`
- Change `aiven_billing_group`: migrate to the Plugin Framework
- Change `aiven_billing_group`: add `billing_contact_emails` field
- Warn 404 on client retries when deleting Plugin Framework resources: a 5xx on the first delete may be followed
  by a 404 if the resource was already removed.
- Add `aiven_mysql` field `mysql_user_config.migration.dump_tool` (enum): Experimental! Tool to use for database dump
  and restore during migration
- Add `aiven_kafka` field `kafka_user_config.letsencrypt_sasl`: Use a Let's Encrypt certificate authority (CA) for Kafka
  SASL authentication
- Add `aiven_kafka` field `kafka_user_config.sasl_oauthbearer_allowed_urls`: List of allowed URLs for SASL OAUTHBEARER authentication
- Add `aiven_kafka_connect` field `kafka_connect_user_config.sasl_oauthbearer_allowed_urls`: List of allowed URLs for SASL
  OAUTHBEARER authentication
- Change service user resources and data sources: migrate to use generated client: `aiven_kafka_user`, `aiven_mysql_user`,
  `aiven_opensearch_user`, `aiven_pg_user`
- Add `aiven_pg` field `pg_user_config.enable_ha_replica_dns`: Creates a dedicated read-only DNS that automatically falls
  back to the primary if standby nodes are unavailable
- Remove docs for `aiven_redis` and `aiven_redis_user` resources: The Redis service has reached end of life.
- Add `aiven_kafka_mirrormaker` field `kafka_mirrormaker_user_config.sasl_oauthbearer_allowed_urls`: List of allowed URLs
  for SASL OAUTHBEARER authentication
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_model_access_control_enabled`: Enable
  or disable model access control for ML Commons
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_native_memory_threshold`: Native memory
  threshold percentage for ML Commons
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.ml_commons_only_run_on_ml_node`: Enable or disable
  running ML Commons tasks only on ML nodes
- Change `aiven_kafka` field `kafka_user_config.kafka_version` (enum): add `4.1`

## [4.47.0] - 2025-11-12

- Add `aiven_clickhouse_user` resource fields `password_wo` and `password_wo_version`: support for write-only passwords to manage them securely without storing them in state
- Change `aiven_clickhouse_user` resource and data source: migrate to use generated client
- Add `aiven_service_plan` data source: retrieve detailed service plan specifications and pricing information
  for a specific plan and cloud region
- Add `aiven_service_plan_list` data source: query available service plans and their regional availability for a service type
- Change `aiven_organization_address` field `address_lines` type from `Set` to `List` to preserve order of address lines
- Fix `aiven_kafka_quota` added retry logic to handle API eventual consistency
- Improve `aiven_organization`: added retries to `AccountList` for eventual consistency
- Improve `aiven_organization_project`: added retries to the read operation to ensure eventual consistency after creating
  or updating the resource
- Fix `aiven_organization_application_user_token`: prevent `full_token` from being lost after running `terraform refresh`
- Add `aiven_opensearch` field `opensearch_user_config.jwt`: OpenSearch JWT Configuration
- Add `aiven_pg` field `pg_user_config.pg.io_combine_limit`: EXPERIMENTAL: Controls the largest I/O size in operations
  that combine I/O in 8kB units
- Add `aiven_pg` field `pg_user_config.pg.io_max_combine_limit`: EXPERIMENTAL: Controls the largest I/O size in operations
  that combine I/O in 8kB units, and silently limits the user-settable parameter io_combine_limit
- Add `aiven_pg` field `pg_user_config.pg.io_max_concurrency`: EXPERIMENTAL: Controls the maximum number of I/O operations
  that one process can execute simultaneously
- Add `aiven_pg` field `pg_user_config.pg.io_method` (enum): EXPERIMENTAL: Controls the maximum number of I/O operations
  that one process can execute simultaneously
- Add `aiven_pg` field `pg_user_config.pg.io_workers`: EXPERIMENTAL: Number of IO worker processes, for io_method=worker.
  Version 18 and up only
- Change `aiven_kafka_topic`: do not set "config" block in the state if no user-defined configuration values exist. This
  change prepares for future Plugin Framework migration which doesn't support computed+optional blocks
- Change `aiven_influxdb` resource field `influxdb_user_config`: deprecate: This property is deprecated
- Upgraded `go` version to `1.25`
- Change `aiven_service_component` datasource field `usage` (enum): add `ha_replica`
- Add `aiven_organization_user_group_list` data source: List all user groups within an organization

## [4.46.1] - 2025-10-27

- Fix `aiven_kafka` user config field `kafka_diskless` being sent empty to the API

## [4.46.0] - 2025-10-09

- Added `maintenance_window_enabled` field to service resources: Indicates whether the maintenance window is currently enabled for this service.
- Added service plan validation during `terraform plan`
- Add `aiven_kafka_topic` field `config.diskless_enable`: Indicates whether diskless should be enabled.
  This is only available for BYOC services with Diskless feature enabled.
- Add `aiven_pg` field `pg_user_config.node_count`: Number of nodes for the service.
- Remove redundant `aiven_kafka_topic` field `config.inkless_enable`: The field was not propagated to the client.
  Please, use `diskless_enable` instead.
- Remove `aiven_opensearch` field `opensearch_user_config.custom_keystores`: the block is missing a required field `settings`.

## [4.45.1] - 2025-09-30

- Change `aiven_pg` field `pg_user_config.pg_version` (enum): add `18`

## [4.45.0] - 2025-09-25

- Deprecated `timeouts.default` attribute. The `timeouts.default` attribute is now deprecated and will be removed
  in a future major version. Use specific CRUD timeouts (`create`, `read`, `update`, `delete`) instead. See the [Migration
  Guide](https://github.com/aiven/terraform-provider-aiven/blob/main/docs/guides/update-deprecated-resources.md) for more information.
- Add end-of-life service warnings for existing services
- Remove beta flag from `aiven_organization_project` resource and datasource
- Change field `disk_space_used`: remove deprecation notice as this field is a computed read-only field that shows current
  disk usage
- Deprecate `aiven_kafka_topic` field `config.message_format_version` in Kafka 4.0+: this configuration is removed
  and any supplied value will be ignored; for services upgraded to 4.0+, the returned value may be `"None"`.
- Added validation for services `maintenance_window_time`: requires HH:mm:ss format
- Add `aiven_kafka` field `kafka_user_config.kafka.log_message_timestamp_after_max_ms`: The maximum difference allowed
  between the timestamp when a broker receives a message and the timestamp specified in the message
- Add `aiven_kafka` field `kafka_user_config.kafka.log_message_timestamp_before_max_ms`: The maximum difference allowed
  between the timestamp when a broker receives a message and the timestamp specified in the message
- Add `aiven_opensearch` field `opensearch_user_config.custom_keystores`: Allow to register custom keystores in OpenSearch
- Change `aiven_opensearch` field `opensearch_user_config.opensearch_version` (enum): add `2.19`
- Add `aiven_kafka` field `kafka_user_config.kafka_diskless`: Kafka Diskless configuration values
- Change `aiven_kafka` field `kafka_user_config.kafka_version` (enum): add `4.0`

## [4.44.0] - 2025-08-14

- Change `aiven_m3aggregator` resource field `m3aggregator_user_config`: deprecate: This property is deprecated
- Change `aiven_m3db` resource field `m3db_user_config`: deprecate: This property is deprecated
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_batch_num_messages`: The maximum
  number of messages in a batch sent to Kafka
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_batch_size`: The maximum size
  in bytes of a batch of messages sent to Kafka
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_compression_codec` (enum)
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_compression_level`: The compression
  level to use when sending a batch of messages to Kafka
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_linger_ms`: The time in milliseconds
  to wait for additional messages before sending a batch
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_queue_buffering_max_kbytes`:
  The maximum size of the buffer in kilobytes before sending
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_queue_buffering_max_messages`:
  The maximum number of messages to buffer before sending
- Add `aiven_service_integration` field `clickhouse_kafka_user_config.tables.producer_request_required_acks`: The number
  of acknowledgements the leader broker must receive from ISR brokers before responding to the request: 0=Broker does
  not send any response/ack to client, -1 will block until message is committed by all in sync replicas (ISRs)

## [4.43.0] - 2025-07-22

- Improve `aiven_pg_database`: check if database exists before creation to prevent conflicts during API retries
- Refactor `aiven_pg_database`: use generated client, validate service power state during database operations
- Add `aiven_kafka` field `kafka_user_config.single_zone.availability_zone`: The availability zone to use for the service.
  This is only used when enabled is set to true
- Add `aiven_service_integration` field `clickhouse_credentials_user_config`: ClickhouseCredentials user configurable settings
- Change `aiven_account_team_project` field `team_type` (enum): remove `organization:idps:write`
- Change `aiven_organization_permission` resource field `permissions.permissions` (enum): remove `organization:idps:write`
- Change `aiven_project_user` field `member_type` (enum): remove `organization:idps:write`
- Fix datasource `aiven_organization`: mark `id` field as required since the datasource cannot be read with computed-only fields
- Add `aiven_alloydbomni` field `alloydbomni_user_config.pg.max_sync_workers_per_subscription`: Maximum number
  of synchronization workers per subscription
- Add `aiven_mysql` field `mysql_user_config.mysql_incremental_backup`: MySQL incremental backup configuration
- Add `aiven_pg` field `pg_user_config.pg.max_connections`: PostgreSQL maximum number of concurrent connections
  to the database server
- Add `aiven_pg` field `pg_user_config.pg.max_sync_workers_per_subscription`: Maximum number of synchronization workers per subscription

## [4.42.0] - 2025-06-23

- Fix `project_vpc_id` bug where it could not be set to null due to incorrect `Computed` attribute configuration (PR #1846). ⚠️ **Warning:** When upgrading, verify your service VPC settings are correct - services without this field will be deployed to the public internet as expected.
- Add `aiven_kafka_topic` field `config.inkless_enable`: Indicates whether inkless should be enabled. This is only available for BYOC services with Inkless feature enabled.
- `aiven_clickhouse_grant`: The resource will no longer attempt to manage or interfere with privileges granted
  on ClickHouse Named Collections. This prevents potential errors when such grants are managed externally.
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.cluster_filecache_remote_data_ratio`: Defines a limit
  of how much total remote data can be referenced as a ratio of the size of the disk reserved for the file cache
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.cluster_remote_store`
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.node_search_cache_size`: Defines a limit of how much
  total remote data can be referenced as a ratio of the size of the disk reserved for the file cache
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.remote_store`
- Change `aiven_organization_billing_group` and `aiven_organization_billing_group_list`: field `billing_currency` renamed to `currency`
- Add `aiven_clickhouse` field `clickhouse_user_config.enable_ipv6`: Register AAAA DNS records for the service, and allow
  IPv6 packets to service ports.
- Change service field `ip_filter`: max items ~~`2048`~~ → `8000`
- Change service field `ip_filter_object`: max items ~~`2048`~~ → `8000`
- Change service field `ip_filter_string`: max items ~~`2048`~~ → `8000`

## [4.41.0] - 2025-05-30

- Add `aiven_organization_permission` conflict validation for newly created resources
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.enable_snapshot_api`: Enable/Disable snapshot
  API for custom repositories, this requires security management to be enabled.

## [4.40.0] - 2025-05-14

- Deprecate `aiven_organization.tenant_id` field. The field is not used in the API anymore.
- Change `aiven_organization_user_list.billing_groups` to type `Set`. The order is not guaranteed.
- Fix `aiven_clickhouse_grant.privilege_grant.privilege` case validation.
- Rename `aiven_organization_address` field `company_name` -> `name`, mark as required.
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.enable_searchable_snapshots`: Enable searchable snapshots.
- Remove `aiven_kafka_topic.config.unclean_leader_election_enable` deprecation
- Fix the provider crash when `*_user_config` dynamic block values are known during the apply phase.
- Ignores case sensitive privileges in `aiven_clickhouse_grant.privilege_grant.privilege` resource.
- Ignore 404 error when deleting `aiven_organization_group_project` resource.

## [4.39.0] - 2025-04-24

- Add `aiven_alloydbomni` field `alloydbomni_user_config.pgaudit`: System-wide settings for the pgaudit extension
- Add `aiven_kafka` field `kafka_user_config.kafka_connect_plugin_versions`: The plugin selected by the user
- Change `aiven_kafka_topic` field `config.message_format_version` (enum): add `4.0-IV0`, `4.0`
- Change `aiven_pg` field `pg_user_config.pgaudit`: remove deprecation
- Added `base_port` to the `aiven_organization_project` resource
- Deprecated `is_super_admin` in the `aiven_organization_application_user` resource
- Fixed `aiven_clickhouse_grant` when setting database to wildcard (*)
- Fixed `aiven_clickhouse_grant` allow setting S3 privilege

## [4.38.0] - 2025-04-10

- Upgraded `go` version to `1.24`
- Change `aiven_kafka_topic` field `config.message_format_version` (enum): add `4.1-IV0`, `4.1`
- Add `aiven_organization_address` resource & datasource
- Add `aiven_organization_billing` resource & datasource and `aiven_organization_billing_list` datasource
- Promoted `aiven_organization_user_list` datasource from Beta to GA
- Add `kafka_ssl_ca` field in service components
- Added `ca_cert` field to `aiven_organization_project` resource
- Marked `parent_id` field as required in `aiven_organization_project` resource
- Allowed to move `aiven_organization_project` resource between different organizations
- Add `aiven_clickhouse` field `clickhouse_user_config.backup_hour`: The hour of day (in UTC) when backup for the service is started
- Add `aiven_clickhouse` field `clickhouse_user_config.backup_minute`: The minute of an hour when backup for the service is started
- Change `aiven_kafka` field `kafka_user_config.kafka_version` (enum): add `3.9`
- Fix `aiven_clickhouse_grant` import
- Fix `aiven_clickhouse_database` import

## [4.37.0] - 2025-03-12

- Fix user config plan suppresses `false` values
- Fix `terraform import` for various resources
- Fix `aiven_organization_application_user`: improve delete operation
- Improve `aiven_organiztion_permission`: use `PermissionsSet` endpoint to set permissions
- Restricted `organization_group_project` resource modification
- Restricted `project_user` resource modification
- Add `aiven_organization_application_user_token` resource field `ip_allowlist`: List of allowed IP ranges.
- Change `aiven_account_team_project` field `team_type` (enum): add `organization:billing:read`, `organization:billing:write`
- Add `aiven_kafka` field `kafka_user_config.kafka_rest_config.consumer_idle_disconnect_timeout`: Specifies the maximum
  duration (in seconds) a client can remain idle before it is deleted
- Change `aiven_organization_permission` resource field `permissions.permissions` (enum): add `organization:billing:read`, `organization:billing:write`
- Change `aiven_project_user` field `member_type` (enum): add `organization:billing:read`, `organization:billing:write`
- Change `aiven_service_integration` field `clickhouse_kafka_user_config.tables`: max items ~~`100`~~ → `400`
- Add `aiven_valkey` field `valkey_user_config.enable_ipv6`: Register AAAA DNS records for the service, and allow IPv6
  packets to service ports.
- Add `aiven_valkey` field `valkey_user_config.valkey_active_expire_effort`: Valkey reclaims expired keys both when
  accessed and in the background
- Add `aiven_opensearch` field `opensearch_user_config.opensearch.disk_watermarks`: Watermark settings
- Add `aiven_opensearch` field `opensearch_user_config.azure_migration.readonly`: Whether the repository is read-only.
  Default: `false`.
- Add `aiven_opensearch` field `opensearch_user_config.gcs_migration.readonly`: Whether the repository is read-only.
  Default: `false`.
- Add `aiven_opensearch` field `opensearch_user_config.s3_migration.readonly`: Whether the repository is read-only.
  Default: `false`.
  - Change `aiven_kafka_native_acl` field `host`: Gets default value from API if not provided, mark as computed.
- Add `aiven_governance_access` resource.

## [4.36.0] - 2025-02-20

- Added `aiven_organization_vpc` beta resource and data source
- Added `aiven_aws_org_vpc_peering_connection` beta resource and data source
- Added `aiven_gcp_org_vpc_peering_connection` beta resource and data source
- Added `aiven_azure_org_vpc_peering_connection` beta resource and data source

## [4.35.0] - 2025-02-18

- Fix `aiven_service_integration` type `clickhouse_kafka` crashes when a table is removed
- Added `aiven_organization_project` beta resource

## [4.34.2] - 2025-02-13

- Fix `ip_filter`, suppress plan for the new `ip_filter` default value (`::/0`) when a new service is created
- Change `aiven_opensearch` field `opensearch_user_config.opensearch.auth_failure_listeners.ip_rate_limiting`: deprecate:
  This property is deprecated

## [4.34.1] - 2025-02-07

- Fix `organization_user_group` import

## [4.34.0] - 2025-01-29

- Fix `pg_user`: throws an error when the password is modified directly in the service
- Enable `read_replica` service integration for `aiven_redis` and `aiven_valkey` resources
- Add `disaster_recovery` service integration type support
- Add `aiven_flink_jar_application`, `aiven_flink_jar_application_version` and `aiven_flink_jar_application_deployment` BETA resources
- Fix: services always created in the default VPC of the same cloud, when `project_vpc_id` wasn't set
- Change `aiven_account_team_project` field `team_type` (enum): add `organization:networking:read`, `organization:networking:write`
- Change `aiven_organization_permission` resource field `permissions.permissions` (enum):
  add `organization:networking:read`, `organization:networking:write`
- Change `aiven_project_user` field `member_type` (enum): add `organization:networking:read`, `organization:networking:write`
- Change `aiven_service_integration_endpoint` field `endpoint_type` (enum): add `external_azure_blob_storage`
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `project_user` resource/data source
- Add `aiven_valkey` field `valkey_user_config.frequent_snapshots`: When enabled, Valkey will create frequent local RDB snapshots

## [4.33.0] - 2025-01-16

- Fix `pg_user` gets 404 error on create
- Add `aiven_flink` resource and datasource field `flink_user_config.custom_code`: Enable to upload Custom JARs for Flink applications.
- Add `aiven_grafana` resource and datasource field `grafana_user_config.dashboard_scenes_enabled`: Enable
  use of the Grafana Scenes Library as the dashboard engine
- Add `aiven_kafka_connect` resource and datasource field `kafka_connect_user_config.plugin_versions`: The plugin selected by the user
- Add `aiven_opensearch` resource and datasource field `opensearch_user_config.opensearch.cluster_search_request_slowlog`
- Add `aiven_opensearch` resource and datasource field `opensearch_user_config.opensearch.enable_remote_backed_storage`:
  Enable remote-backed storage.
- Add `aiven_service_integration_endpoint` resource and datasource field `external_azure_blob_storage_user_config`:
  ExternalAzureBlobStorage user configurable settings

## [4.32.0] - 2025-01-14

- Add `aiven_kafka_quota` resource
- Add `aiven_opensearch` resource and datasource field
  `opensearch_user_config.opensearch.cluster_routing_allocation_balance_prefer_primary`: When set to true, OpenSearch
  attempts to evenly distribute the primary shards between the cluster nodes
- Add `aiven_opensearch` resource and datasource field `opensearch_user_config.opensearch.segrep`: Segment Replication
  Backpressure Settings
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `account` resource/data source
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `account_authentication` resource/data source
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `account_team` resource/data source
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `account_team_member` resource/data source
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `account_team_project` resource/data source
- Replaced `aiven-go-client/v2` with `aiven/go-client-codegen` in `aiven_pg_user` resource/data source
- Fix `aiven_pg_user` creating in bulk occasionally results in a 404 error
- Use `aiven_pg_user` handlers and schema in `aiven_alloydbomni_user` resource
- Ensure the service user's password is updated correctly

## [4.31.1] - 2024-12-23

- Validate whether the `aiven_project.billing_group` field has changed before calling admin API

## [4.31.0] - 2024-12-18

- Add `alloydbomni` BETA resource and datasource
- Add `aiven_alloydbomni_user` BETA resource and datasource
- Add `aiven_alloydbomni_database` BETA resource and datasource
- Fix `terraform plan`: new resources don't display zero values for user configuration options
- Add `aiven_service_integration` resource and datasource field `destination_service_project`: Destination service project name
- Add `aiven_service_integration` resource and datasource field `source_service_project`: Source service project name
- Change `aiven_account_team_project` resource and datasource field `team_type` (enum): remove
  `organization:billing:read`, `organization:billing:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`, `organization:projects:write`
- Add `aiven_alloydbomni` resource and datasource field `alloydbomni_user_config.pg.password_encryption` (enum)
- Change `aiven_flink` resource and datasource field `flink_user_config.flink_version` (enum): add `1.20`
- Add `aiven_opensearch` resource and datasource field
  `opensearch_user_config.opensearch_dashboards.multiple_data_source_enabled`: Enable or disable multiple data sources
  in OpenSearch Dashboards
- Change `aiven_organization_permission` resource field `permissions.permissions` (enum): remove
  `organization:billing:read`, `organization:billing:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`, `organization:projects:write`
- Add `aiven_pg` resource and datasource field `pg_user_config.pg.password_encryption` (enum)
- Change `aiven_pg` resource and datasource field `pg_user_config.additional_backup_regions`: remove deprecation
- Change `aiven_pg` resource and datasource field `pg_user_config.pg_version` (enum): add `17`
- Change `aiven_project_user` resource and datasource field `member_type` (enum): remove `organization:billing:read`,
  `organization:billing:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`, `organization:projects:write`

## [4.30.0] - 2024-12-05

- Add `aiven_kafka_native_acl` resource
- Add `aiven_opensearch` resource field `opensearch_user_config.opensearch.search_insights_top_queries`
- Add `aiven_thanos` resource field `thanos_user_config.private_access`: Allow access to selected service ports from
  private networks
- Add `aiven_thanos` resource field `thanos_user_config.privatelink_access`: Allow access to selected service components
  through Privatelink
- Add `aiven_opensearch` datasource field `opensearch_user_config.opensearch.search_insights_top_queries`
- Add `aiven_thanos` datasource field `thanos_user_config.private_access`: Allow access to selected service ports from
  private networks
- Add `aiven_thanos` datasource field `thanos_user_config.privatelink_access`: Allow access to selected service components
  through Privatelink
- Add `aiven_service_integration_endpoint` resource field `datadog_user_config.extra_tags_prefix`: Extra tags prefix.
  Defaults to aiven.
- Add `aiven_service_integration_endpoint` datasource field `datadog_user_config.extra_tags_prefix`: Extra tags prefix.
  Defaults to aiven.
- Add `exactly_once_delivery_enabled` field to `aiven_mirrormaker_replication_flow`: Whether to enable exactly-once message delivery for Mirrormaker replication flow

## [4.29.0] - 2024-11-14

- Add support for `autoscaler` service integration
- Add `aiven_opensearch` resource field `opensearch_user_config.azure_migration.include_aliases`: Whether to restore
  aliases alongside their associated indexes
- Add `aiven_opensearch` resource field `opensearch_user_config.gcs_migration.include_aliases`: Whether to restore aliases
  alongside their associated indexes
- Add `aiven_opensearch` resource field `opensearch_user_config.s3_migration.include_aliases`: Whether to restore aliases
  alongside their associated indexes
- Add `aiven_opensearch` datasource field `opensearch_user_config.gcs_migration.include_aliases`: Whether to restore
  aliases alongside their associated indexes
- Add `aiven_opensearch` datasource field `opensearch_user_config.azure_migration.include_aliases`: Whether to restore
  aliases alongside their associated indexes
- Add `aiven_opensearch` datasource field `opensearch_user_config.s3_migration.include_aliases`: Whether to restore
  aliases alongside their associated indexes
- Change `aiven_cassandra` resource field `cassandra_user_config.additional_backup_regions`: remove deprecation
- Change `aiven_cassandra` datasource field `cassandra_user_config.additional_backup_regions`: remove deprecation
- Add `aiven_influxdb` resource field `influxdb_user_config.private_access.user_backup`: Allow clients to connect
  to user_backup with a DNS name that always resolves to the service's private IP addresses
- Add `aiven_influxdb` resource field `influxdb_user_config.privatelink_access.user_backup`: Enable user_backup.
- Add `aiven_influxdb` resource field `influxdb_user_config.public_access.user_backup`: Allow clients to connect
  to user_backup from the public internet for service nodes that are in a project VPC or another type of private network.
- Add `aiven_thanos` resource field `thanos_user_config.receiver_ingesting`: CommonReceive.
- Add `aiven_thanos` resource field `thanos_user_config.receiver_routing`: ThanosReceiveRouting.
- Add `aiven_thanos` resource field `thanos_user_config.ruler`: ThanosRuler.
- Add `aiven_thanos` resource field `thanos_user_config.store`: ThanosStore.
- Add `aiven_influxdb` datasource field `influxdb_user_config.private_access.user_backup`: Allow clients to connect
  to user_backup with a DNS name that always resolves to the service's private IP addresses
- Add `aiven_influxdb` datasource field `influxdb_user_config.privatelink_access.user_backup`: Enable user_backup.
- Add `aiven_influxdb` datasource field `influxdb_user_config.public_access.user_backup`: Allow clients to connect
  to user_backup from the public internet for service nodes that are in a project VPC or another type of private network.
- Add `aiven_thanos` datasource field `thanos_user_config.receiver_ingesting`: CommonReceive.
- Add `aiven_thanos` datasource field `thanos_user_config.receiver_routing`: ThanosReceiveRouting.
- Add `aiven_thanos` datasource field `thanos_user_config.ruler`: ThanosRuler.
- Add `aiven_thanos` datasource field `thanos_user_config.store`: ThanosStore.
- Change `aiven_account_team_project` resource field `team_type`: add `organization:app_users:write`,
  `organization:audit_logs:read`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`,
  `organization:groups:write`, `organization:idps:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`,
  `organization:projects:write`, `organization:users:write`, `project:services:write`, `role:organization:admin`,
  `role:services:maintenance`, `role:services:recover`, `service:data:write`, `service:secrets:read`,
  `service:users:write`, remove `services:maintenance`
- Change `aiven_opensearch` resource field `opensearch_user_config.azure_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_opensearch` resource field `opensearch_user_config.gcs_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_opensearch` resource field `opensearch_user_config.s3_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_organization_permission` resource field `permissions.permissions`: add `organization:app_users:write`,
  `organization:audit_logs:read`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`,
  `organization:groups:write`, `organization:idps:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`,
  `organization:projects:write`, `organization:users:write`, `project:services:write`, `role:organization:admin`,
  `role:services:maintenance`, `role:services:recover`, `service:data:write`, `service:secrets:read`,
  `service:users:write`, remove `services:maintenance`
- Change `aiven_organization_permission` resource field `resource_type`: add `organization_unit`, `organization`
- Change `aiven_project_user` resource field `member_type`: add `organization:app_users:write`,
  `organization:audit_logs:read`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`,
  `organization:groups:write`, `organization:idps:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`,
  `organization:projects:write`, `organization:users:write`, `project:services:write`, `role:organization:admin`,
  `role:services:maintenance`, `role:services:recover`, `service:data:write`, `service:secrets:read`,
  `service:users:write`, remove `services:maintenance`
- Change `aiven_account_team_project` datasource field `team_type`: add `organization:app_users:write`,
  `organization:audit_logs:read`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`,
  `organization:groups:write`, `organization:idps:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`,
  `organization:projects:write`, `organization:users:write`, `project:services:write`, `role:organization:admin`,
  `role:services:maintenance`, `role:services:recover`, `service:data:write`, `service:secrets:read`,
  `service:users:write`, remove `services:maintenance`
- Change `aiven_opensearch` datasource field `opensearch_user_config.azure_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_opensearch` datasource field `opensearch_user_config.gcs_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_opensearch` datasource field `opensearch_user_config.s3_migration.indices`: optional ~~`true`~~ → `false`
- Change `aiven_project_user` datasource field `member_type`: add `organization:app_users:write`,
  `organization:audit_logs:read`, `organization:billing:read`, `organization:billing:write`, `organization:domains:write`,
  `organization:groups:write`, `organization:idps:write`, `organization:network:read`, `organization:network:write`,
  `organization:permissions:read`, `organization:permissions:write`, `organization:projects:read`,
  `organization:projects:write`, `organization:users:write`, `project:services:write`, `role:organization:admin`,
  `role:services:maintenance`, `role:services:recover`, `service:data:write`, `service:secrets:read`,
  `service:users:write`, remove `services:maintenance`

## [4.28.0] - 2024-10-21

- Fix `aiven_project`: can't migrate from `account_id` (deprecated) to `parent_id`
- Add `aiven_organization_user_list` beta resource
- Run client-side validation for `aiven_kafka_schema` AVRO type schema

## [4.27.0] - 2024-10-09

- Remove `aiven_thanos` from beta resources
- Removes `receiver_ingesting_remote_write_uri` and `store_uri` Thanos connection info fields
- Adds `stringtype` to `flink_external_postgresql_user_config` service integration
- Fix `terraform import` for services with additional disk space or read replica service integration

## [4.26.0] - 2024-09-25

- Remove `aiven_valkey` from beta resources
- Remove `aiven_valkey_user` from beta resources
- Adds`aiven_organization_permission` example
- Add capability to map external service user with internal aiven user with external_identity data source

## [4.25.0] - 2024-09-17

- Fix `aiven_kafka_connector`: increase create polling timeout
- Add experimental `aiven_organization_permission` resource
- Add `prefix_path_depth` to `kafka_user_config.kafka_connect_secret_providers.vault`
- Add `backup_hour` and `backup_minute` to `redis_user_config` and `valkey_user_config`
- Add user configuration options for `external_s3`, `external_clickhouse` and `external_mysql` integration endpoint types
- Use `ServiceGet` from the code-generated client
- Use the code-generated client to manage `aiven_service_integration` and `aiven_service_integration_endpoint`
- Use Go 1.23
- Add capability to set description and owner group per `aiven_kafka_topic`

## [4.24.0] - 2024-08-21

- Recursively mark attributes of sensitive blocks as sensitive due to an [issue in Terraform](https://github.com/hashicorp/terraform-plugin-sdk/issues/201)

## [4.23.0] - 2024-08-19

- Use enum choices from [code-generated client](https://github.com/aiven/go-client-codegen)
- Add missing enum choices to resource descriptions: `aiven_project_user` and `aiven_mysql_user`
- Mark more `aiven_grafana`, `aiven_opensearch` and `aiven_service_integration_endpoint` sensitive fields

## [4.22.0] - 2024-08-02

- Show "create" plan for missing `aiven_kafka_schema`
- Update to the latest user configuration settings [b4f7493](https://github.com/aiven/terraform-provider-aiven/commit/b4f7493fd642dfd5eb96ba3768a5d1fbebd8af78)

## [4.21.0] - 2024-07-23

- Fix `aiven_transit_gateway_vpc_attachment`: remove `peer_region` deprecation, mark the field as create only.
- Add `aiven_valkey` resource as a beta resource
- Add `aiven_valkey_user` resource as a beta resource
- Temporarily remove the `aiven_project_user` deprecation until we find a suitable alternative.

## [4.20.0] - 2024-06-26

- Mark several sensitive user config fields as "sensitive"
- Fix aiven-go-client dependency version
- Fix `aiven_organization_user_group` resource - `name` field is required
- Use `TypeSet` for `config_properties_exclude`

## [4.19.1] - 2024-05-05

- Add `config_properties_exclude` attribute to `aiven_mirrormaker_replication_flow` resource

## [4.19.0] - 2024-05-28

- Add `is_super_admin` flag to `aiven_organization_application_user` resource
- Add `aiven_mirrormaker_replication_flow` replication factor
- Remove `aiven_mirrormaker_replication_flow` global mutex, the backend has been fixed
- Remove service version validation to allow running new service versions without the provider upgrade
- Fix `aiven_organization_application_user_token` crashes with empty optional fields
- Fix `ip_filter` conversion issue

## [4.18.0] - 2024-05-22

- Fix `ip_filter`, `ip_filter_string`, and `ip_filter_object` crash when receive an unexpected type
- Add missing connection info fields to various service types

## [4.17.0] - 2024-05-07

- Fix `aiven_kafka_connector` fails to create resource with 201 error
- Remove the beta flag from `aiven_organization_application_user` and `aiven_organization_application_user_token` resources
- Fix incorrect token string used in Plugin Framework version of the provider

## [4.16.0] - 2024-04-30

- Fix incorrect timeout values used in certain cases
- Fix sending `aiven_kafka_topic` config default values
- Fix sending `false` values in `aiven_kafka_topic` config
- Fix `aiven_pg` user config fields with `__dot__` substring in name
- Validate `aiven_kafka_topic` topic name conflict on `terraform plan`
- Mark service connection info blocks as `sensitive`. See SDK [bug](https://github.com/hashicorp/terraform-plugin-sdk/issues/201).
- Remove redundant service connection info fields
- Add Thanos resource (`aiven_thanos`) to allow for the creation and management of Thanos services (currently available as beta)

## [4.15.0] - 2024-03-21

- Add Dragonfly resource (`aiven_dragonfly`) to allow for the creation and management of Dragonfly services
- Use new user config generator to generate service integration and service integration endpoint configs
- Fix `aiven_kafka_schema` version update
- Add `external_aws_cloudwatch_logs`, `external_elasticsearch_logs_user_config`, `external_opensearch_logs_user_config`,
  `prometheus_user_config` service integration configs
- Fix `aiven_kafka_schema` Protobuf normalization
- Fix `aiven_service_integration_endpoint` for `external_postgresql` type
- Add `AIVEN_ALLOW_IP_FILTER_PURGE` environment variable to allow purging of IP filters. This is a safety feature to
  prevent accidental purging of IP filters, which can lead to loss of access to services. To enable purging, set the
  environment variable to any value before running Terraform commands.
- Use `TypeSet` for `ip_filter_object`
- Fix incorrect behavior of `aiven_mirrormaker_replication_flow` schema fields:
  - `sync_group_offsets_enabled`
  - `sync_group_offsets_interval_seconds`
  - `emit_backward_heartbeats_enabled`
  - `offset_syncs_topic_location`
  - `replication_policy_class`
- Remove the beta flag for `aiven_organization_user_group_member` and `aiven_organization_group_project` resources

## [4.14.0] - 2024-02-20

- Refactor deprecated `resource.StateChangeConf`/`resource.StateRefreshFunc` usage to their equivalent with `retry`
- Fix `aiven_kafka_schema` JSON object diff suppress function
- Use new user config generator to generate service configs
- Use `TypeSet` for `ip_filter`, `ip_filter_string` fields
- Fix `aiven_organization_user_group` resource - `description` field is required
- Use golang 1.22
- Output explicitly `termination_protection = true -> false` when service property is removed
- Fix `aiven_flink_application_deployment` deletion

## [4.13.3] - 2024-01-29

- Update example code in flink_application_version docs to be valid and not use deprecated schema members
- Fix `aiven_organization_user_group_member` deletion

## [4.13.2] - 2024-01-25

- Fix `aiven_organization_group_member` fill model
- Add `aiven_flink` service deletiong check

## [4.13.1] - 2024-01-19

- Fix `aiven_organization_user` datasource get method

## [4.13.0] - 2024-01-12

- Add organization application users support
- Add organization application user tokens support
- Configure "insufficient broker" error retries timeout
- Enable `local_retention_*` fields in `aiven_kafka_topic` resource
- Validate that `local_retention_bytes` is not bigger than `retention_bytes`

## [4.12.1] - 2024-01-05

- Temporarily disable `local_retention_*` fields in `aiven_kafka_topic` resource

## [4.12.0] - 2024-01-03

- Fix insufficient brokers error when create kafka topic
- Tiered storage support for `aiven_kafka_topic` resource

## [4.11.0] - 2024-01-02

- Add support for `aiven_organization_group_project`. Please note that this resource is in the beta stage, and to use it, you would need to set the environment variable PROVIDER_AIVEN_ENABLE_BETA to a non-zero value.
- Deprecating `aiven_organization_user` resource and update data source logic that will be used instead of the corresponding resource

## [4.10.0] - 2023-12-27

- Deprecating `project_user`, `account_team` and `account_team_member` resources
- Deprecate `account_authentication` resource. Resource creation is removed, while other operations are still possible.
- Fix unmarshalling empty userconfig crash
- Never skip basic auth username/password in service integrations user config options when sending them to the API
- Add `emit_backward_heartbeats_enabled` field support in Mirrormaker replication flow
- Add validation for email fields in `account_team_member`, `organization_user` and `project_user` resources to check
  if email is lowercase and valid
- Add `connection_uri` field to components of all services. This field contains connection information for the
  component, and is a combination of the `host` and `port` fields
- Add `external_postgresql` and `external_google_cloud_bigquery` service integration endpoints
- Do not return error on `aiven_account_team_member` deletion if the member does not exist
- Deprecating `aiven_organization_user` resource and update data source logic that will be used instead of the corresponding resource
- Retry kafka topic creation error `Cluster only has N broker(s), cannot set replication factor to M`
- Fix Kafka Topic migration issues from V3 to V4.
- Fix V3 to V4 migration issue related to cloud_name diff.
- Add support for the `aiven_organization_user_group_member` resource, allowing the association of groups with the users. Please note that this resource is in the beta stage, and to use it, you would need to set the environment variable PROVIDER_AIVEN_ENABLE_BETA to a non-zero value.

## [4.9.4] - 2023-12-13

- Fix race issues with `aiven_mirrormaker_replication_flow` on create/update/delete operations
- Add `tech_emails` to services

## [4.9.3] - 2023-10-27

- Deprecating `project_user`, `account_team` and `account_team_member` resources
- Fix incorrect read context in MySQL user resource
- Improve Kafka Topic creation and read performance

## [4.9.2] - 2023-10-04

- Fix `aiven_organization_user` created time serialization

## [4.9.1] - 2023-10-03

- Allow to modify `pg_user` replication settings
- Fix `aiven_project_user` 409 error handling
- Allow usage of `protobuf` schema in Kafka

## [4.9.0] - 2023-09-18

- Fix IP Filter migrations error
- Fix `aiven_transit_gateway_vpc_attachment` resource update
- Fix service IP filters normalization
- Fix improper omitting in `ToAPI`
- Add OpenSearch Security Plugin support (`aiven_opensearch_security_plugin_config` resource)
- Deprecate `add_account_owners_admin_access` and `use_source_project_billing_group` fields in `aiven_project` resource

## [4.8.1] - 2023-08-23

- Add Organization User Groups support
- Fixed incorrect `account_id` behavior in mixed constraint setup in `aiven_project` resource
- Use updated aiven-go-client with enhanced retries
- Change `plan` from optional to required
- Improve `disk_space` deprecation message to become more explicit to migrating users
- Fix account deletion flakiness
- Make `aiven_organization` resource and data source use Terraform Plugin Framework
- Add `scheduled_rebalance_max_delay_ms` property to `aiven_kafka` and `aiven_kafka_connect`
- Add `openid` property to `aiven_opensearch`
- Add `auto_login` property to `aiven_grafana`
- Add GCP private service connect (Privatelink) support

## [4.7.0] - 2023-07-11

- Add `parent_id` field in `aiven_project` and `aiven_billing_group` resources
  - This field accepts either organization or account ID
- Deprecated `account_id` in `aiven_project` and `aiven_billing_group` resources
  - Please use `parent_id` instead, `account_id` is going to be removed in the next major release
- Fix `parent_id` storing mechanism in `aiven_organizational_unit`
- Fix `aiven_kafka_schema` import produced non-empty plan for `compatibility_level` attribute
- Add `aiven_organization_user` resource and data source

## [4.6.0] - 2023-06-28

- Fix wrong ID used for `organization` resources
- Add `aiven_flink_application_deployment` resource

## [4.5.0] - 2023-06-14

- Fix not being able to be set `ip_filter` and similar array fields in user config options to an empty array
- `aiven_kafka_topic` field `unclean_leader_election_enable` is deprecated
- Fix CIDRs handled improperly in VPC resources
- Deprecate `peer_region` field of `aiven_transit_gateway_vpc_attachment` resource
- Un-deprecated `aiven_account_team_project`, it will be deprecated when there is an alternative

## [4.4.1] - 2023-06-01

- Suppress diff for `schema_type` on `aiven_kafka_schema` resource import
- Improve Kafka Topic 404 error handling
- Use default validation.StringInSlice

## [4.4.0] - 2023-05-23

- Set `TypeSet` for `user_peer_network_cidrs` field
- Added `aiven_organization` and `aiven_organizational_unit` resources and corresponding data sources
- Deprecated the `aiven_account` resource, added a hint for the following fields that won't be supported in the future:
  - `account_id` (should use `id` instead)
  - `primary_billing_group_id`
  - `owner_team_id`
  - `is_account_owner`
- Deprecated `aiven_account_team_project` resource

## [4.3.0] - 2023-05-10

- Added docs and validation for `aiven_service_integration_endpoint`
- Dropped `signalfx` from supported integration types
- Fix MySQL user creation authentication field
- Fix Account SAML Field mapping set method
- Adjust generated SQL for ClickHouse privilege grants
- Fix `required` not generated for top level fields for user config options
- Deprecate `karapace` option on `aiven_kafka` schema
- Deprecate service `disk_space` field
- Fix `required` properties not always sent to the API for user config options

## [4.2.1] - 2023-04-06

- Add GCP virtual network peering example
- Fix add conflicting with logic for M3DB `namespaces` and `ip_filters`
- Fix double apply necessity when migrating from `ip_filter` to `ip_filter_object` and similar fields

## [4.2.0] - 2023-03-29

- Add `aiven_m3db` specific configuration options
- Fix `aiven_kafka_topic`: add client-side validation for the `partitions` field
- Make `config` field of `aiven_kafka_connector` resource non-sensitive
- Add string-suffixed alias fields for `ip_filter` and `namespaces` user config options

## [4.1.3] - 2023-03-22

- Fix the provider not working completely due to incorrect Plugin Framework configuration

## [4.1.2] - 2023-03-21

- Fix for "to API" converter for objects and arrays

## [4.1.1] - 2023-03-15

- Fix `aiven_kafka_topic` create. Now conflicts if topic exists

## [4.1.0] - 2023-03-07

- Fix `add_account_owners_admin_access` type issue
- Add service integration `integration_type` enum validation
- Rename `aiven_flink_application_version` field `sources` and `sinks` to `source` and `sink`

## [4.0.0] - 2023-02-24

- Mark `ip_filter` and `namespaces` user configuration options as deprecated
- Make schema fields use strict types instead of string
- Add support for strict types in diff functions
- Add `stateupgrader` package which aims to assist with upgrading from v3.x to v4.0.0
- Remove deprecated resources (with data sources): `aiven_database`, `aiven_service_user`, `aiven_vpc_peering_connection`
- Remove deprecated resources: `aiven_flink_table` and `aiven_flink_job`
- Switch to Terraform plugin framework
- Add support for Terraform protocol version 6

## [3.12.1] - 2023-02-16

- Fix `CreateOnlyDiffSuppressFunc`
- Fix `maintenance_window_dow` set `never` blocks resource update
- Fix Kafka `default_acl` field acting incorrectly on import and creation

## [3.12.0] - 2023-02-10

- Fix user config serialization with null values only
- Fix incorrect state name spelling in Flink resource
- Add `aiven_flink_application` resource
- Add `aiven_flink_application_version` resource
- Add `external_aws_cloudwatch_metrics` integration type

## [3.11.0] - 2023-01-09

- Fix races in tests
- Add support for normalization of `ip_filter_object` user config options
- Improve team member deletion
- Recreate missing kafka topics

## [3.10.0] - 2022-12-14

- Add ClickHouse examples:
  - Standalone service
  - Integration with Kafka source
  - Integration with PostgreSQL source
- Fix VPC peering ID parser
- Add `offset_syncs_topic_location` support for `aiven_mirrormaker_replication_flow` resource
- Add `ssl` and `kafka_authentication_method` output support in service components
- Fix `admin_username` and `admin_password` fields diff

## [3.9.0] - 2022-12-01

- Add static schema generator for user config options
- Add `ip_filter_object` and `namespaces_object` user config options which are meant to extend the existing `ip_filter` and `namespaces` ones
- Revert `datasource_project_vpc` `cloud_name` and `project` deprecations
- Add extra timeout for `kafka_connect` service integration create
- Support `clickhouse_kafka` integration type in `aiven_service_integration`
- Fix `aiven_transit_gateway_vpc_attachment` fails to parse ID
- Prevent generation of `Default` field in static schema generator
- Add `self_link` field to `aiven_gcp_vpc_peering_connection` resource
- Support `clickhouse_postgresql_user_config` integration type in `aiven_service_integration`

## [3.8.1] - 2022-11-10

- Fix `GetServiceUserValidateFunc`
- Fix provider panics on `terraform import` with invalid vpc peering id
- Fix Azure vpc peering connection import
- Fix project create/update with `add_account_owners_admin_access` field
- Add OpenSearch external integration endpoint
- Add `aiven_pg_user` import example to docs
- Extend converter for the service user configuration options `ip_filter` object format
- Fix `aiven_azure_privatelink_connection_approval` import

## [3.8.0] - 2022-09-30

- Fix `aiven_gcp_vpc_peering_connection` creation
- Improve static IP error handling end messaging
- Fix `aiven_account_authentication` resource update, add tests
- Change `aiven_project_vpc` datasource behaviour
- Fix `aiven_service_component` optional parameters filters
- Return mirrormaker user config option
- Update user config options
- Add a converter for the service user configuration options `ip_filter` object format
- Fix the Kafka service `default_acl` criteria for the deletion of default ACLs
- Don't send empty `additional_backup_regions` to the API
- Update available ClickHouse service integrations

## [3.7.0] - 2022-09-30

- Update to the official name Aiven Provider for Terraform
- Replace older links from help.aiven.io to docs.aiven.io
- Change Flink version to 1.15
- Fix empty `user_config` and empty `ip_filters`
- Fix `tools/` consistency
- Add support for `is_account_owner` field
- Forcefully send user_config on service integration update, add `datadog_user_config`
- Add user config options schema generation
- Drop Kafka Mirrormaker 1 support as it is no longer supported by the API and was broken
- Add missing examples
- `static_ips` schema type change from list to set
- Add postgres example test
- Add cron job to run examples tests

## [3.6.0] - 2022-08-31

- Add additional disk space support
- Update disk space on refresh
- Remove the `retention_hours` logic from the `aiven_kafka_topic` resource

## [3.5.1] - 2022-08-16

- Add service disk space custom diff 404 error handling
- Fix VPC peering connection custom diff

## [3.5.0] - 2022-08-10

- Add custom diff for all types of VPC peering connections that check if a VPC connection already exists before creation
- Add error handling for service `project_vpc_id` field
- Fix version `ldflag`
- Beautify and rework `Makefile`
- Add `make` targets `build` and `build-dev`
- Add sweeper for account authentication
- Make use of `BUILD_DEV_DIR` in `Makefile`
- Use Changelog Enforcer GitHub Action
- Security fix for GitHub Actions workflows
- Fix `Makefile` acceptance tests command
- Fix Changelog Enforcer GitHub Actions workflow
- Make `Makefile` variables env changeable
- Add `dependabot.yml`
- Prevent Changelog Enforcer GitHub Actions workflow from triggering for PRs from `dependabot[bot]`
- Add `no changelog` label check in `changelog-enforcer.yml`
- Add Dependency Review workflow
- Update Changelog Enforcer workflow
- Add CodeQL workflow
- Add `opensearch_index` support to `aiven_flink_table`
- Add not found checks to the Kafka availability waiter
- Add PostgreSQL max connections and PgBouncer outputs
- Perform general code clean-up and add `revive` linter
- Add support for new user configuration options

## [3.4.0] - 2022-07-26

- Small static IP import fix
- Add acceptance test for validating 404 error handling during import
- Disable `fail-fast` on acceptance tests
- Replaced every `schema.Resource.Importer.StateContext` to `schema.ImportStatePassthroughContext`
- Got rid of all unnecessary `d.SetId("")` calls
- Replaced `vpc.parsePeeringVPCId` with `schemautil.SplitResourceID`
- Made `schemautil.SplitResourceID` throw an error when the resulting amount of parts is not equal to expected
- Marked deprecated resources deprecated
- Dropped deprecated resources from sample project
- Added *.terraform.lock.hcl to .gitignore
- Update account authentication SAML fields
- Add Flink SQL validation
- Add outputs example to the sample project

## [3.3.1] - 2022-07-15

- Fix mark user config of `aiven_kafka_connector` as sensitive as it may contain credentials
- Kafka Topic availability waiter optimization
- Fix `aiven_billing_group` datasource
- Build and use go 1.18

## [3.3.0] - 2022-07-14

- Fix auto generated documentation by bumping tfplugindocs to latest version
- Fix typos in docs and examples
- Minor acceptance tests updates
- Update the 404 error handling behavior during import
- Use SDKv2 `schema.ImportStatePassthroughContext` as the importer state function
- Add Kafka `aiven_kafka_user.username` validation similar to Kafka ACL resource
- Add scheduled CI sweep job
- Add acceptance test for modifying service's user config
- Add support for `auto_join_team_id` in account authentication resource
- Fix PostgreSQL acceptance test with `static_ips` to actually check for their existence after service's creation
- Add acceptance test coverage for modification of `static_ips` in Terraform configs (via PostgreSQL)
- Fix `CustomizeDiffCheckStaticIpDisassociation` behavior
- Made it possible to delete static IPs in a single step, without dissociating them
- Fix typo in sweeper
- Fix acceptance test `TestAccAivenKafkaACL_basic`
- Add support for Kafka Schema Registry Access Control Lists resource
- Fix release actions
- Build with go 1.17

## [3.2.1] - 2022-06-29

- Fix documentation for M3DB namespaces and other documentation and examples improvements
- Fix `aiven_service_integration` poke the Kafka connect API to ensure the creation of subsequent connectors
- Change acceptance tests Terraform formating with `katbyte/terrafmt`
- Add issue and pull request templates
- Add community-related documentation
- Fix Kafka Connector's `config.name` validation
- Change acceptance tests Kafka service plan from `business-4` to `startup-2`
- Fix VPC peering connection import
- Add the CI sweep feature and rework the GitHub CI pipeline
- Refine datasource service component error message
- Fix Redis service creation when persistence is off
- Allow retrieving Project VPC data-source by ID

## [3.2.0] - 2022-06-21

- Fix typos in documentation and examples
- Fix Redis service creation when persistence is off
- Allow retrieving project VPC by ID

## [3.1.0] - 2022-06-13

- Add Kafka schema JSON support
- Add support for new `aiven_flink_table` fields
- Expose `aiven_kafka_acl` internal Aiven ID
- Fix `aiven_project` creation handling, if a project exists, then error if trying to create it again
- Add copy from billing group support
- Add service tags support
- Add project tags support
- Fix typos and errors in documentation and examples

## [3.0.0] - 2022-05-13

- `aiven_service` and `aiven_elasticsearch` resources were deleted
- `aiven_project` resource previously deprecated schema field were deleted
  Deprecated resources and data-sources:
- `aiven_database`
- `aiven_service_user`
- `aiven_vpc_peering_connection`
  New resources and data-sources:
- `aiven_aws_vpc_peering_connection`
- `aiven_azure_vpc_peering_connection`
- `aiven_gcp_vpc_peering_connection`
- `aiven_influxdb_user`
- `aiven_influxdb_database`
- `aiven_mysql_user`
- `aiven_mysql_database`
- `aiven_redis_user`
- `aiven_pg_user`
- `aiven_pg_database`
- `aiven_cassandra_user`
- `aiven_m3db_user`
- `aiven_m3db_user`
- `aiven_opensearch_user`
- `aiven_kafka_user`
- `aiven_clickhouse_user`
- `aiven_clickhouse_database`

## [2.7.3] - 2022-05-02

- Add missing user configuration option `thread_pool_index_size`

## [2.7.2] - 2022-04-22

- Add support for new user configuration options
- Add support for `primary_billing_group_id` to account
- Fix project resource import and read for deprecated billing group fields
- Update project resource creation such that the default billing group wouldn't be created

## [2.7.1] - 2022-04-04

- Fix account team member deletion
- Remove Elasticsearch acceptance tests
- Fix missing kafka service username and password fields

## [2.7.0] - 2022-02-18

- Add support for `aiven_clickhouse_grant` resource
- Fix `aiven_kafka` karapace migration
- Update `aiven_kafka_connector` examples
- Fix `aiven_kafka` resource 404 handling
- Add support for `aiven_clickhouse_role`
- Minor documentation and acceptance tests updates
- Add documentation for `azure_privatelink_connection_approval` resource
- Add implement importer for `aiven_static_ip`
- Fix `aiven_flink_table` possible startup modes for kafka

## [2.6.0] - 2022-02-04

- Add provider version to user agent
- Add support for `aiven_static_ip` resource
- Add support for `aiven_azure_privatelink_connection_approval` resource
- Add support for `aiven_clickhouse`, `aiven_clickhouse_user` and `aiven_clickhouse_database` resources
- Add comment trigger for acceptance tests
- Minor changes in the layout and tooling

## [2.5.0] - 2022-01-14

- Add a new field to `aiven_service_user` resource - Postgres Allow Replication

## [2.4.3] - 2022-01-13

- Add forgotten 'disk_space_used' attribute to the deprecated service resource

## [2.4.2] - 2022-01-12

- mark service_user.password as computed again

## [2.4.1] - 2022-01-11

- Reformat embedded terraform manifests
- Disable service `disk_space` default values propagation
- Add ClickHouse service beta support
- Validation of `kafka_schema` during `terraform plan` (only for schema update, not for initial creation)
- Fix saml auth provider URL's
- `aiven_kafka_topic` resource optimizations
- Fix a typo in the account acceptance test
- Fix project creation with `account_id` empty and add possibility to dissociate project from an account by not
  setting `account_id`
- Fix typos in documentation and examples
- Add `resource_elasticsearch_acl` acceptance tests
- Improve logging for service waiter

## [2.4.0] - 2021-12-01

- Add data source support for `aiven_billing_group`
- Sync flink api
- Add support for dynamic disk sizes in service creation and updates
- Add support for Kafka service Confluent SR/REST to Karapace migration

## [2.3.2] - 2021-11-10

- Fix bug in `resource_service_integration` that would lead to configs that are doubly applied, resulting in API errors

## [2.3.1] - 2021-11-05

- Fix `aiven_transit_gateway_vpc_attachment` update operation
- Fix `ip_filter` sorting order issue
- Fix issue with importing an OS that was migrated from ES in the webconsole

## [2.3.0] - 2021-10-22

- Add Flink support that includes: `aiven_flink`, `aiven_flink_table` and `aiven_flink_job` resources
- Autogenerated documentation
- Change service's `user_config` array behaviour
- Add support for `oneOf` user configuration option type
- Add Debug mode and documentation
- Add a new field `add_account_owners_admin_access` to the `aiven_project` resource
- Add Azure Privatelink support
- Fix typo in OpenSearch resource docs

## [2.2.1] - 2021-09-24

- Add support for new `aiven_mirrormaker_replication_flow` fields
- Add `aiven_connection_pool` username field optional
- Fix invalid argument name in opensearch example

## [2.2.0] - 2021-09-21

- Split `aiven_elasticsearch_acl` into `aiven_elasticsearch_acl_config` and `aiven_elasticsearch_acl_rule`
- Deprecated `aiven_elasticsearch_acl` and `aiven_elasticsearch`
- Add Opensearch support
- Add support for new user configuration options
- Add service integration creation waiter
- Add short (card's last 4 digit) card id support to a `aiven_billing_group` resource
- Rework Aiven API 409 error handling
- Fix Opensearch and Elasticsearch index_patterns deletion
- Fix `aiven_project` billing email apply loop

## [2.1.19] - 2021-08-26

- Add code of conduct
- Improve acceptance tests and documentation
- Add none existing resource handling

## [2.1.18] - 2021-08-10

- Change service integration behaviour
- Fix vpc peering connection deletion error handling
- Add GitHub golangci-lint workflow and make codebase compliant with the new code checks
- Fix `aiven_transit_gateway_vpc_attachment` crashing issue

## [2.1.17] - 2021-07-09

- Add a new field to `aiven_service_user` resource - Redis ACL Channels

## [2.1.16] - 2021-07-01

- Add `delete_retention_ms` to `aiven_kafka_topic` resource read method
- Add `use_source_project_billing_group` support for `aiven_project` resource
- Add service integration `endpoint_id` validation
- Add VPC peering connection `state_info` field type conversion

## [2.1.15] - 2021-06-14

- Add database deletion waiter
- Remove default values for user configuration options
- Improve documentation and examples
  - Add Prometheus integration example
  - Add example for Datadog metrics integration

## [2.1.14] - 2021-05-18

- Fix kafka topic acceptance test destroy check
- Fix `aiven_project_user` read method
- Use golang 1.16
- Remove GitHub pages and supporting code
- Rework documentation and examples
  - New README file structure
  - Removed the Getting Started guide and merged its contents on `docs/index.md`
  - Splitting `docs/index.md` contents in other pages on the guides
  - In examples use data source for the Aiven Project instead of resource
  - In examples use `aiven_<svc>` resource instead of `aiven_service`

## [2.1.13] - 2021-05-07

- Resend `aiven_account_team_member` and `project_user` invitations if expired

## [2.1.12] - 2021-04-20

- Improve documentation
  - Add missing import instructions
  - Add `aiven_billing_group` documentation
  - Fix required and optional `aiven_connection_pool` options
  - Updates to `MirrorMaker` arguments list
- Fix error message for prometheus user creation
- Fix project `technical_emails` and `billing_emails` fields schema
- Add support for new user configuration options
- Add MySQL example

## [2.1.11] - 2021-04-09

- Add support for Kafka Topic Tags
- Fix project name updates
- Improve documentation and examples

## [2.1.10] - 2021-04-01

- Improve documentation and error handling
- Add support to copy billing group from source project during creation
- Kafka Topic creation and availability improvements
- Change Kafka Topic resource read logic for deprecated fields
- Add support for new user configuration options
- Add examples using external kafka schema file
- Fix account team project update function typo

## [2.1.9] - 2021-03-11

- Add support for AWS Privatelink

## [2.1.8] - 2021-03-04

- Add support for new user configuration options
- Azure fields settings for VPC peering connection refactoring
- Add example initial configuration for GCP Marketplace
- Improve documentation and error messages
- Add empty string validation for OptionalStringToX conversion

## [2.1.7] - 2021-02-11

- Fix `lc_ctype` PostgreSQL database parameter
- Minor documentation improvements

## [2.1.6] - 2021-02-02

- Add Kafka Topic graceful deletion logic
- New Kafka Topic waiter and caching logic, uses v2 endpoint when available.
- Add security policy
- Improve project refresh handling when card id is incorrect
- Uses latest Terraform SDK v2.4.2
- Minor documentation improvements

## [2.1.5] - 2021-01-21

- Add support for renaming projects (only allowed for projects with no powered on services)
- Use latest go-client which fixes Kafka Topic consumer group parsing issue
- Add support for new user configuration options
- Update documentation with the newly available user configuration options
- Kafka topic availability improvements

## [2.1.4] - 2021-01-15

- Improve Kafka Topic caching
- Billing group: change project fields behaviour

## [2.1.3] - 2021-01-11

- Add support for PG upgrade check task
- Use latest go-client version
- Add support for billing groups resource
- Add support for new service user configuration options
- Add support for new service integrations user configuration options
- Use Terraform SDK v2 function instead of deprecated
- Improve formatting of the code and remove unused functions
- Fix project vpc error handling
- Update service user and service integration documentation
- Fix account team member error handling
- Remove travis ci config

## [2.1.2] - 2020-12-09

- Change VPC peering connection state handling
- Add terraform modules related docs
- Add context support for vpc peering connection
- Add service user new password support
- Extend and improve acceptance tests
- Add project resource diff suppress logic for optional fields
- Add Kafka User Configuration options max values
- Add Redis ACL support to a `service_user` resource
- Fixed docs for mandatory kafka topic params which were marked optional
- Add service integration external user configuration settings

## [2.1.1] - 2020-11-26

- Add new `aiven_project` resource attributes
- Add MirrorMaker examples
- Add new acceptance tests and change settings
- Add support for new user configuration options and service integrations
- Add Terraform version to user agent
- Update Golang requirements
- Add support for GitHub Actions
- Improve service already exists error handling
- Fix kafka topic creation typo
- Fix float to string conversion

## [2.1.0] - 2020-11-16

- Terraform plugin sdk v2 upgrade
- Update documentation: variety of minor updates which includes fix typos / grammar
- Add `is not found` error handling for delete action for all resources
- Add `already exists` error handling for create action for all resources
- Update examples
- Optimise Kafka Topic resource performance
- Fix Kafka Topic empty config issue
- Add example initial configuration for Timescale Cloud
- Add guide for documenting issues encountered during upgrades

## [2.0.11] - 2020-10-27

- Add support for new user configuration options related to Kafka, Kafka Schema Registry, Kafka Connect, Elasticsearch
  and M3 services.

## [2.0.10] - 2020-10-23

- Fix a bug related to Kafka Topic cache layer
- Small documentation improvements

## [2.0.9] - 2020-10-22

- Add support for M3 DB and M3 Aggregator, these services are currently in beta and available
  only for selected customers; currently, components for both of these services are under development.

## [2.0.8] - 2020-10-20

- Add support for new kafka topic features
- Use go-client v1.5.10
- Improve documentation
- Add support for new user configuration options
- Simplify certain part of the code
- Fix Kafka Topic validation since value that is coming from API overflows int

## [2.0.7] - 2020-10-08

- Documentation re-formatting and enhancement
- Temporarily disable docs auto-generation
- Change Kafka Topic resource `retention_hours` behaviour according to API specification
- Use latest go-client version v1.5.9
- Use golang 1.15

## [2.0.6] - 2020-09-23

- Fix README typo in the link to the prometheus/kafka example
- Fix links for kafka schemas example
- Do not change Kafka Schema compatibility level if it is empty or omitted
- Update VPC peering connection documentation

## [2.0.5] - 2020-09-17

- Extend service integration endpoint, add user configuration options
  - `external_aws_cloudwatch_logs`
  - `external_google_cloud_logging`
  - `external_kafka`
  - `jolokia`
  - `signalfx`
- Add support for new user configuration options
- Add Azure specific behaviour for VPC peering connection resource

## [2.0.4] - 2020-09-11

- Add kafka connector read waiter
- Fix Transit Gateway VPC Attachment Azure fields issue

## [2.0.3] - 2020-09-08

- Extend VPC peering connection creation with new azure related optional fields

## [2.0.2] - 2020-09-04

- Add kafka schema subject compatibility level configuration
- Use go-client v1.5.8
- Add support for -1 user configuration options when min value can be below zero
- Update user configuration options
- Small improvements: fixed tests, formatting and documentation

## [2.0.1] - 2020-08-26

- Add support for service component `aiven_service_component` data source
- Add accounts examples and update documentation
- Add PG example and documentation
- Fix vpc `user_peer_network_cidrs` type conversion problem
- Add support for goreleaser

## [2.0.0] - 2020-08-18

- Migration to Terraform Plugin SDK 0.12
- Add transit gateway vpc attachment documentation
- Add mongo sink connector examples and tests
- Kafka ACL regex modification
- New resources:
  - `aiven_pg` PostgreSQL service
  - `aiven_cassandra` Cassandra service
  - `aiven_elasticsearch` Elasticsearch service
  - `aiven_grafana` Grafana service
  - `aiven_influxdb` Influxdb service
  - `aiven_redis` Redis service
  - `aiven_mysql` MySQL service
  - `aiven_kafka` Kafka service
  - `aiven_kafka_connect` Kafka Connect service
  - `aiven_kafka_mirrormaker` Kafka Mirrormaker 2 service

## [1.3.5] - 2020-08-11

Add support for transit gateway vpc attachment

## [1.3.4] - 2020-08-10

- Expose new azure config parameters in aiven_vpc_peering_connection resource
- Add support for new user configuration options

## [1.3.3] - 2020-08-06

Fix account team projects resource project reference bug

## [1.3.2] - 2020-07-21

- Force static compilation
- Fix user configuration options array of objects format bug
- Extend elasticsearch acceptance test
- Add support for new user configuration options

## [1.3.1] - 2020-06-30

Improve vpc_id error handling for vpc peering connection

## [1.3.0] - 2020-06-18

- Add support for Kafka Mirrormaker 2
- User go-client 1.5.5
- User service configuration options refactoring
- Fix Kafka ACL data source
- Add GitHub Pages support
- Add support for Terraform native timeouts
- Add support for Accounts Authentication
- Kafka ACL allow wildcard for username
- Replace Packr2 with go generate

## [1.2.4] - 2020-05-07

- Speed up kafka topic availability waiter
- Kafka Connect examples
- TF client timings added for the following resources:
  - aiven_vpc_peering_connection
  - aiven_project_vpc
  - aiven_service
  - aiven_kafka_topic

## [1.2.3] - 2020-03-30

Add backwards compatibility for old TF state files created before Kafka `topic` field was renamed to `topic_name`.

## [1.2.2] - 2020-03-10

- Grafana service waits until Grafana is reachable publicly (only works in case `public_access.grafana`
  configuration options is set to `true` and IP filter is set to default `0.0.0.0/0`) during resource creation or
  update.
- Project VPC resource graceful deletion.

## [1.2.1] - 2020-03-02

Terraform client-side termination protection for resources:
- aiven_kafka_topic
- aiven_database

## [1.2.0] - 2020-02-18

- Following new types of resources have been added:
  - account
  - account_team
  - account_team_member
  - account_team_project
- New configuration options
- Fix for a read-only replica service types
- Service specific acceptance tests

## [1.1.6] - 2020-02-07

Fix for a problem that appears for normal boolean user configuration settings

## [1.1.5] - 2020-02-07

Fix for a problem that appears for optional bool user configuration settings

## [1.1.4] - 2020-02-03

- Acceptance tests
- Fix <service>\_user_config population problem during import

## [1.1.3] - 2020-01-24

Service pg_user_config variant configuration option remove default value.

## [1.1.2] - 2020-01-22

- Fix for <service>\_user_config Boolean fields without default value.
- Upgrade golang version to 1.13.
- Allow the API token to be read from an env var.

## [1.1.1] - 2020-01-14

Add VPC Peering Connections `state_info` property

## [1.1.0] - 2020-01-13

Terraform support for Kafka Schema's, Kafka Connectors and Service Components

## [1.0.20] - 2020-01-03

Terraform support for Elasticsearch ACLs

## [1.0.19] - 2019-12-23

Update all service configuration attributes to match latest definitions.

## [1.0.18] - 2019-12-09

Enable Kafka topics caching and add support of the Aiven terraform plugin on Windows

## [1.0.17] - 2019-09-16

Do not explicitly wait for Kafka auxiliary services to start up in an
attempt to fix issues with Kafka service create operation timing out.

## [1.0.16] - 2019-09-02

Update all service configuration attributes to match latest
definitions.

## [1.0.15] - 2019-08-19

Switch to using packr v2

## [1.0.14] - 2019-08-16

Datasource support

## [1.0.13] - 2019-08-12

Handle API errors gracefully during Kafka topic creation.

## [1.0.12] - 2019-08-08

Always wait for VPC state to become active before treating it as created.
Mark more URIs as sensitive.

## [1.0.11] - 2019-08-06

Suppress invalid update when maintenance window is unset.
Handle lc_collate and lc_ctype database attributes better.
Report Terraform provider version to server.
Treat service_uri as sensitive to avoid showing password in plain text.
Fix importing existing aiven_database resource.
Support external Elasticsearch integration.
Update available advanced configuration options.

## [1.0.10] - 2019-06-10

Switch to using go.mod
Support cross-region VPC Peering.

## [1.0.9] - 2019-04-26

Build with CGO_ENABLED=0.

## [1.0.8] - 2019-04-03

Wait for VPC to reach active state before creating service.
Don't wait for Kafka aux services if network restrictions may apply.

## [1.0.7] - 2019-03-29

Support managing MySQL services. Update all service and integration
configuration attributes match latest definitions from server.

## [1.0.6] - 2019-03-11

Fix service_port type to make it properly available.
Use latest service info on create/update to make service specific
connection info available.

## [1.0.5] - 2019-02-05

Improve retry logic in some error cases.

## [1.0.4] - 2019-01-07

Fix service_username property for services.

## [1.0.3] - 2018-12-11

Ensure Kafka topic creation succeeds immediately after service creation.
Support setting service maintenance window.
Provide cloud provider's VPC peering connection ID (AWS only).

## [1.0.2] - 2018-11-21

Support for Prometheus integration and some new user config values.

## [1.0.1] - 2018-10-08

Support termination_protection property for services.

## [1.0.0] - 2018-09-27

Support all Aiven resource types. Also large changes to previously
supported resource types, such as full support for all user config
options.
**NOTE**: This version is not backwards compatible with older versions.
