---
page_title: "aiven_kafka Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an Aiven for Apache Kafka® https://aiven.io/docs/products/kafka service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_kafka (Resource)

Creates and manages an [Aiven for Apache Kafka®](https://aiven.io/docs/products/kafka) service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_kafka" "example" {
  project      = "my-project" // Force new
  service_name = "my-kafka" // Force new
  plan         = "business-4"

  // OPTIONAL FIELDS
  additional_disk_space   = "30GiB"
  cloud_name              = "google-europe-west1"
  default_acl             = true
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
  tag {
    key   = "foo"
    value = "foo"
  }
  tech_emails {
    email = "jane@example.com"
  }
  termination_protection = false

  /* COMPUTED FIELDS
  components = [{
    component                   = "foo"
    connection_uri              = "foo"
    host                        = "foo"
    kafka_authentication_method = "certificate"
    kafka_ssl_ca                = "letsencrypt"
    port                        = 42
    privatelink_connection_id   = "foo"
    route                       = "dynamic"
    ssl                         = true
    usage                       = "disaster_recovery"
  }]
  disk_space_cap     = "foo"
  disk_space_default = "foo"
  disk_space_step    = "foo"
  disk_space_used    = "foo"
  kafka = [{
    access_cert         = "foo"
    access_key          = "foo"
    connect_uri         = "foo"
    rest_uri            = "foo"
    schema_registry_uri = "foo"
    uris                = ["foo"]
  }]
  maintenance_window_enabled = true
  service_host               = "foo"
  service_password           = "password123"
  service_port               = 42
  service_type               = "kafka"
  service_uri                = "foo"
  service_username           = "foo"
  state                      = "POWEROFF"
  */
}
```

## Schema

### Required

- `plan` (String) Plans define the computing resources allocated for the service. The plan names lowercase alphanumeric values in the format `TIER-MEMORY`, for example: `business-8` or `startup-32`. The available options can be seen on the [Aiven pricing page](https://aiven.io/pricing). Kafka Classic plan names are shown in the [Aiven Console](https://console.aiven.io). When changing to a smaller plan, the new plan must have enough disk space to store all current data. Switching to a plan with fewer nodes is not supported for all services. Length must be between `1` and `128`. Must match pattern: `^[a-z][a-z0-9_-]*[a-z0-9]$`.
- `project` (String) The name of the project this resource belongs to. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) Specifies the actual name of the service. The name cannot be changed later without destroying and re-creating the service so name should be picked based on intended service usage rather than current attributes. Length must be between `1` and `64`. Changing this property forces recreation of the resource.

### Optional

- `additional_disk_space` (String) Add [disk storage](https://aiven.io/docs/platform/howto/add-storage-space) to the default disk space defined by the `plan`. The increment size depends on the service type, cloud provider and plan; see the `disk_space_step` attribute for the value that applies to your service. The maximum value also depends on the service type and cloud provider. Removing additional storage causes the service nodes to go through a rolling restart, and there might be a short downtime for services without an autoscaler integration or high availability capabilities. The field can be safely removed when autoscaler is enabled without causing any changes. The field conflicts with `disk_space`. Must match pattern: `^[1-9][0-9]*(GiB|G)$`.
- `cloud_name` (String) The cloud provider and region the service is hosted in. The format is `provider-region`, for example: `google-europe-west1`. The [available cloud regions](https://aiven.io/docs/platform/reference/list_of_clouds) can differ per project and service. Changing this value [migrates the service to another cloud provider or region](https://aiven.io/docs/platform/howto/migrate-services-cloud-region). The migration runs in the background and includes a DNS update to redirect traffic to the new region. Most services experience no downtime, but some databases may have a brief interruption during DNS propagation. Length must be between `1` and `256`.
- `cmk_id` (String) UUID of the Customer Managed Key (CMK) used to apply [bring your own key (BYOK) encryption](https://aiven.io/docs/platform/howto/bring-your-own-key) to this service's data at rest. You can register a CMK for an Aiven project using the `aiven_cmk` resource. Removing this attribute doesn't remove the CMK association. To remove it from this service, set this attribute to the all-zero UUID `00000000-0000-0000-0000-000000000000`. Length must be exactly `36`.
- `default_acl` (Boolean) Create a default wildcard Kafka ACL. Changing it after the creation doesn't change the ACLs. The default value is `true`.
- `disk_space` (String) Service disk space to set. Possible values depend on the service type, the cloud provider and the project. Reducing will result in the service rebalancing. The field conflicts with `additional_disk_space`. Must match pattern: `^[1-9][0-9]*(GiB|G)$`.
- `kafka_user_config` (Block List, Max: 1) Kafka user configurable settings. **Warning:** There's no way to reset advanced configuration options to default. Options that you add cannot be removed later (see [below for nested schema](#nestedblock--kafka_user_config))
- `karapace` (Boolean, Deprecated) Switch the service to use [Karapace](https://aiven.io/docs/products/kafka/karapace) for schema registry and REST proxy. This attribute is deprecated, use `schema_registry` and `kafka_rest` instead. **Deprecated**: Usage of this field is discouraged.
- `maintenance_window_dow` (String) Day of week when maintenance operations should be performed. One monday, tuesday, wednesday, etc. The possible values are `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday` and `sunday`.
- `maintenance_window_time` (String) Time of day when maintenance operations should be performed. UTC time in HH:mm:ss format. Must match pattern: `^(2[0-3]|[01][0-9]):[0-5][0-9]:[0-5][0-9]$`.
- `project_vpc_id` (String) Specifies the VPC the service should run in. If the value is not set, the service runs on the Public Internet. When set, the value should be given as a reference to set up dependencies correctly, and the VPC must be in the same cloud and region as the service itself. The service can be freely moved to and from VPC after creation, but doing so triggers migration to new servers, so the operation can take a significant amount of time to complete if the service has a lot of data.
- `service_integrations` (Block Set) Service integrations to specify when creating a service. Not applied after initial service creation (see [below for nested schema](#nestedblock--service_integrations))
- `static_ips` (Set of String) Static IPs that are going to be associated with this service. Please assign a value using the `toset` function. Once a static ip resource is in the `assigned` state it cannot be unbound from the node again. The default value is `[]`.
- `tag` (Block Set) Tags are key-value pairs that allow you to categorize services (see [below for nested schema](#nestedblock--tag))
- `tech_emails` (Block Set, Max: 10) The email addresses for [service contacts](https://aiven.io/docs/platform/howto/technical-emails), who will receive important alerts and updates about this service. You can also set email contacts at the project level (see [below for nested schema](#nestedblock--tech_emails))
- `termination_protection` (Boolean) Prevents the service from being deleted. It is recommended to set this to `true` for all production services to prevent unintentional service deletion. This does not shield against deleting databases or topics but for services with backups much of the content can at least be restored from backup in case accidental deletion is done. The default value is `false`.
- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `components` (Attributes List) Service component information objects (see [below for nested schema](#nestedatt--components))
- `disk_space_cap` (String) The maximum disk space of the service, possible values depend on the service type, the cloud provider and the project.
- `disk_space_default` (String) The default disk space of the service, possible values depend on the service type, the cloud provider and the project. Its also the minimum value for `disk_space`.
- `disk_space_step` (String) The default disk space step of the service, possible values depend on the service type, the cloud provider and the project. `disk_space` needs to increment from `disk_space_default` by increments of this size.
- `disk_space_used` (String) The disk space that the service is currently using. This is the sum of the `plan` default disk space and `additional_disk_space` in human-readable format (for example: `90GiB`).
- `id` (String) Resource ID composed as: `project/service_name`.
- `kafka` (Attributes List, Max: 1, Sensitive) Kafka server connection details (see [below for nested schema](#nestedatt--kafka))
- `maintenance_window_enabled` (Boolean) Indicates whether the maintenance window is currently enabled for this service.
- `service_host` (String) The hostname of the service.
- `service_password` (String, Sensitive) Password used for connecting to the service, if applicable.
- `service_port` (Number) The port of the service.
- `service_type` (String) Aiven internal service type code.
- `service_uri` (String, Sensitive) URI for connecting to the service. Service specific info is under "kafka", "pg", etc.
- `service_username` (String) Username used for connecting to the service, if applicable.
- `state` (String) Service state. Services cannot be powered on or off with Terraform. To power a service on or off, [use the Aiven Console or Aiven CLI](https://aiven.io/docs/platform/concepts/service-power-cycle). The possible values are `POWEROFF`, `REBALANCING`, `REBUILDING` and `RUNNING`.

<a id="nestedblock--kafka_user_config"></a>
### Nested Schema for `kafka_user_config`

Optional:

- `aiven_kafka_topic_messages` (Boolean) Allow access to read Kafka topic messages in the Aiven Console and REST API.
- `backup_interval_hours` (Number) Interval in hours between automatic backups. Minimum value is 3 hours. Must be a divisor of 24 (3, 4, 6, 8, 12, 24). (Applicable to ACU plans only). The possible values are `12`, `24`, `3`, `4`, `6` and `8`. Value must be between `3` and `24`.
- `backup_retention_days` (Number) Number of days to retain automatic backups. Backups older than this value will be automatically deleted. (Applicable to ACU plans only). Value must be between `1` and `30`. Example: `7`.
- `custom_domain` (String) Serve the web frontend using a custom CNAME pointing to the Aiven DNS name. When you set a custom domain for a service deployed in a VPC, the service certificate is only created for the `public-*` hostname and the custom domain. Maximum length: `255`. Example: `grafana.example.org`.
- `enable_ipv6` (Boolean) Register AAAA DNS records for the service, and allow IPv6 packets to service ports.
- `follower_fetching` (Block List, Max: 1) Enable follower fetching (see [below for nested schema](#nestedblock--kafka_user_config--follower_fetching))
- `gcp_auth_allowed_urls` (List of String) Allow-list of HTTPS URLs used to validate GCP `credential_source` requests for Kafka Connect.
- `inkless` (Block List, Max: 1) Inkless configuration values (see [below for nested schema](#nestedblock--kafka_user_config--inkless))
- `ip_filter` (Set of String, Deprecated) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter_object` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]`. **Deprecated**: Deprecated. Use `ip_filter_string` instead.
- `ip_filter_object` (Block Set, Max: 8000) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]` (see [below for nested schema](#nestedblock--kafka_user_config--ip_filter_object))
- `ip_filter_string` (Set of String) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_object`. The default value is `[0.0.0.0/0 ::/0]`.
- `kafka` (Block List, Max: 1) Kafka broker configuration values (see [below for nested schema](#nestedblock--kafka_user_config--kafka))
- `kafka_authentication_methods` (Block List, Max: 1) Kafka authentication methods (see [below for nested schema](#nestedblock--kafka_user_config--kafka_authentication_methods))
- `kafka_connect` (Boolean) Enable Kafka Connect service. The default value is `false`.
- `kafka_connect_config` (Block List, Max: 1) Kafka Connect configuration values (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_config))
- `kafka_connect_plugin_versions` (Block List) The plugin selected by the user (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_plugin_versions))
- `kafka_connect_secret_providers` (Block List) Configure external secret providers in order to reference external secrets in connector configuration. Currently Hashicorp Vault (provider: vault, `auth_method`: token) and AWS Secrets Manager (provider: aws, `auth_method`: credentials) are supported. Secrets can be referenced in connector config with `${<provider_name>:<secret_path>:<key_name>}` (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_secret_providers))
- `kafka_diskless` (Block List, Max: 1) When omitted on a new Inkless service, Diskless is enabled by default if the plan, project, cloud, Kafka version and node quota allow it. Set `enabled` explicitly to override (see [below for nested schema](#nestedblock--kafka_user_config--kafka_diskless))
- `kafka_lag_predictor` (Block List, Max: 1) Kafka Lag Predictor configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_lag_predictor))
- `kafka_rest` (Boolean) Enable Kafka-REST service. The default value is `false`.
- `kafka_rest_authorization` (Boolean) Enable authorization in Kafka-REST service.
- `kafka_rest_config` (Block List, Max: 1) Kafka REST configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_rest_config))
- `kafka_sasl_mechanisms` (Block List, Max: 1) Kafka SASL mechanisms (see [below for nested schema](#nestedblock--kafka_user_config--kafka_sasl_mechanisms))
- `kafka_version` (String) Kafka major version. The possible values are `3.8`, `3.9`, `4.1`, `4.2` and `4.3`.
- `karapace_version` (String) Select a Karapace version for this service, or select Latest to use the latest available version automatically. New versions become available after installation during a maintenance update. The possible values are `6.2.1`, `6.2.2`, `6.2.3` and `6.2.4`.
- `letsencrypt_sasl` (Boolean) Use a Let's Encrypt certificate authority (CA) for Kafka SASL authentication. (Default: False).
- `letsencrypt_sasl_privatelink` (Boolean) Use a Let's Encrypt certificate authority (CA) for Kafka SASL authentication via Privatelink. (Default: False).
- `preferred_zones` (List of String) List of preferred zone IDs for service node placement. Nodes will be placed in these zones when available. If a specified zone is unavailable (e.g., due to capacity constraints), nodes will be placed in other available zones to maintain the configured number of zones for availability. Invalid zone IDs are rejected at configuration time. Zone IDs are cloud-specific: AWS uses zone IDs like `euc1-az1`, GCP uses zone names like `europe-west1-a`, and Azure uses `location/zone` format like `germanywestcentral/1`. If `single_zone` is enabled with an `availability_zone`, that setting takes precedence over `preferred_zones`. Changes take effect on next node recreation (e.g., maintenance or plan change). For eligible plans, nodes outside preferred zones are automatically rebalanced once per day.
- `private_access` (Block List, Max: 1) Allow access to selected service ports from private networks (see [below for nested schema](#nestedblock--kafka_user_config--private_access))
- `privatelink_access` (Block List, Max: 1) Allow access to selected service components through Privatelink (see [below for nested schema](#nestedblock--kafka_user_config--privatelink_access))
- `public_access` (Block List, Max: 1) Allow access to selected service ports from the public Internet (see [below for nested schema](#nestedblock--kafka_user_config--public_access))
- `sasl_oauthbearer_allowed_urls` (List of String) List of allowed URLs for SASL OAUTHBEARER authentication. Only HTTPS URLs are allowed for security reasons.
- `schema_registry` (Boolean) Enable Schema-Registry service. The default value is `false`.
- `schema_registry_config` (Block List, Max: 1) Schema Registry configuration (see [below for nested schema](#nestedblock--kafka_user_config--schema_registry_config))
- `service_log` (Boolean) Store logs for the service so that they are available in the HTTP API and console.
- `single_zone` (Block List, Max: 1) Single-zone configuration (see [below for nested schema](#nestedblock--kafka_user_config--single_zone))
- `static_ips` (Boolean) Use static public IP addresses.
- `tiered_storage` (Block List, Max: 1) Tiered storage configuration (see [below for nested schema](#nestedblock--kafka_user_config--tiered_storage))

<a id="nestedblock--kafka_user_config--follower_fetching"></a>
### Nested Schema for `kafka_user_config.follower_fetching`

Optional:

- `enabled` (Boolean) Whether to enable the follower fetching functionality.


<a id="nestedblock--kafka_user_config--inkless"></a>
### Nested Schema for `kafka_user_config.inkless`

Required:

- `enabled` (Boolean) Whether to enable the Inkless functionality. Changing this property forces recreation of the resource.


<a id="nestedblock--kafka_user_config--ip_filter_object"></a>
### Nested Schema for `kafka_user_config.ip_filter_object`

Required:

- `network` (String) CIDR address block. Maximum length: `43`. Example: `10.20.0.0/16`.

Optional:

- `description` (String) Description for IP filter list entry. Maximum length: `1024`. Example: `Production service IP range`.


<a id="nestedblock--kafka_user_config--kafka"></a>
### Nested Schema for `kafka_user_config.kafka`

Optional:

- `audit_log` (Block List, Max: 1) Enable Kafka audit logging by providing this object. Removing it disables the feature. Enabling, updating, or disabling audit logging causes a rolling restart of all Kafka brokers (see [below for nested schema](#nestedblock--kafka_user_config--kafka--audit_log))
- `auto_create_topics_enable` (Boolean) Enable auto-creation of topics. (Default: false).
- `compression_type` (String) Specify the final compression type for a given topic. This configuration accepts the standard compression codecs (`gzip`, `snappy`, `lz4`, `zstd`). It additionally accepts `uncompressed` which is equivalent to no compression; and `producer` which means retain the original compression codec set by the producer.(Default: producer). The possible values are `gzip`, `lz4`, `producer`, `snappy`, `uncompressed` and `zstd`.
- `connections_max_idle_ms` (Number) Idle connections timeout: the server socket processor threads close the connections that idle for longer than this. (Default: 600000 ms (10 minutes)). Value must be between `1000` and `3600000`. Example: `540000`.
- `default_replication_factor` (Number) Replication factor for auto-created topics (Default: 3). Value must be between `1` and `10`.
- `group_consumer_heartbeat_interval_ms` (Number) The heartbeat interval given to the members of a consumer group using the consumer rebalance protocol. Must be between `group.consumer.min.heartbeat.interval.ms` and `group.consumer.max.heartbeat.interval.ms`, and lower than `group.consumer.session.timeout.ms`. (Default: 5000 ms (5 seconds)) Requires Kafka `4.0` or later. Value must be between `500` and `1800000`. Example: `5000`.
- `group_consumer_max_heartbeat_interval_ms` (Number) The maximum heartbeat interval allowed for consumer group members using the consumer rebalance protocol. Must not be less than `group.consumer.min.heartbeat.interval.ms`. (Default: 15000 ms (15 seconds)) Requires Kafka `4.0` or later. Value must be between `500` and `1800000`. Example: `15000`.
- `group_consumer_max_session_timeout_ms` (Number) The maximum session timeout allowed for consumer group members using the consumer rebalance protocol. Must not be less than `group.consumer.min.session.timeout.ms`. (Default: 60000 ms (60 seconds)) Requires Kafka `4.0` or later. Value must be between `1000` and `1800000`. Example: `60000`.
- `group_consumer_min_heartbeat_interval_ms` (Number) The minimum heartbeat interval allowed for consumer group members using the consumer rebalance protocol. Must not be greater than `group.consumer.max.heartbeat.interval.ms`. (Default: 5000 ms (5 seconds)) Requires Kafka `4.0` or later. Value must be between `500` and `1800000`. Example: `5000`.
- `group_consumer_min_session_timeout_ms` (Number) The minimum session timeout allowed for consumer group members using the consumer rebalance protocol. Must not be greater than `group.consumer.max.session.timeout.ms`. (Default: 45000 ms (45 seconds)) Requires Kafka `4.0` or later. Value must be between `1000` and `1800000`. Example: `45000`.
- `group_consumer_session_timeout_ms` (Number) The timeout used to detect consumer group member failures when using the consumer rebalance protocol. Must be between `group.consumer.min.session.timeout.ms` and `group.consumer.max.session.timeout.ms`. (Default: 45000 ms (45 seconds)) Requires Kafka `4.0` or later. Value must be between `1000` and `1800000`. Example: `45000`.
- `group_coordinator_rebalance_protocols` (String) The enabled consumer group rebalance protocols. Use consumer, classic, share, streams to enable Kafka share groups. The possible values are `classic`, `classic,consumer`, `classic,consumer,share`, `classic,consumer,share,streams`, `classic,consumer,streams`, `classic,share` and `classic,streams`.
- `group_initial_rebalance_delay_ms` (Number) The amount of time, in milliseconds, the group coordinator will wait for more consumers to join a new group before performing the first rebalance. A longer delay means potentially fewer rebalances, but increases the time until processing begins. The default value for this is 3 seconds. During development and testing it might be desirable to set this to 0 in order to not delay test execution time. (Default: 3000 ms (3 seconds)). Maximum value: `300000`. Example: `3000`.
- `group_max_session_timeout_ms` (Number) The maximum allowed session timeout for registered consumers. Longer timeouts give consumers more time to process messages in between heartbeats at the cost of a longer time to detect failures. Default: 1800000 ms (30 minutes). Maximum value: `1800000`. Example: `1800000`.
- `group_min_session_timeout_ms` (Number) The minimum allowed session timeout for registered consumers. Longer timeouts give consumers more time to process messages in between heartbeats at the cost of a longer time to detect failures. (Default: 6000 ms (6 seconds)). Maximum value: `60000`. Example: `6000`.
- `group_share_delivery_count_limit` (Number) The maximum delivery attempts for a share-group record. Value must be between `2` and `10`. Example: `5`.
- `group_share_heartbeat_interval_ms` (Number) The heartbeat interval used by share group members. Example: `5000`.
- `group_share_max_groups` (Number) The maximum number of share groups allowed on the broker.
- `group_share_max_heartbeat_interval_ms` (Number) The maximum heartbeat interval allowed for share group members. Example: `15000`.
- `group_share_max_record_lock_duration_ms` (Number) The maximum record lock duration allowed for share groups. Example: `60000`.
- `group_share_max_session_timeout_ms` (Number) The maximum session timeout allowed for share group members. Example: `60000`.
- `group_share_max_size` (Number) The maximum number of members allowed in a share group. Value must be between `10` and `1000`. Example: `200`.
- `group_share_min_heartbeat_interval_ms` (Number) The minimum heartbeat interval allowed for share group members. Example: `5000`.
- `group_share_min_record_lock_duration_ms` (Number) The minimum record lock duration allowed for share groups. Example: `15000`.
- `group_share_min_session_timeout_ms` (Number) The minimum session timeout allowed for share group members. Example: `45000`.
- `group_share_partition_max_record_locks` (Number) The maximum number of record locks allowed per share group partition. Value must be between `100` and `10000`. Example: `2000`.
- `group_share_record_lock_duration_ms` (Number) The duration for which a fetched share-group record is locked. Value must be between `1000` and `3600000`. Example: `30000`.
- `group_share_session_timeout_ms` (Number) The timeout used to detect share group member failures. Example: `45000`.
- `log_cleaner_delete_retention_ms` (Number) How long are delete records retained? (Default: 86400000 (1 day)). Maximum value: `315569260000`. Example: `86400000`.
- `log_cleaner_max_compaction_lag_ms` (Number) The maximum amount of time message will remain uncompacted. Only applicable for logs that are being compacted. (Default: 9223372036854775807 ms (Long.MAX_VALUE)). Value must be between `30000` and `9223372036854775807`.
- `log_cleaner_min_cleanable_ratio` (Number) Controls log compactor frequency. Larger value means more frequent compactions but also more space wasted for logs. Consider setting `log.cleaner.max.compaction.lag.ms` to enforce compactions sooner, instead of setting a very high value for this option. (Default: `0.5`). Maximum value: `1`. Example: `0.5`.
- `log_cleaner_min_compaction_lag_ms` (Number) The minimum time a message will remain uncompacted in the log. Only applicable for logs that are being compacted. (Default: 0 ms). Maximum value: `9223372036854775807`.
- `log_cleanup_policy` (String) The default cleanup policy for segments beyond the retention window (Default: delete). The possible values are `compact`, `compact,delete` and `delete`.
- `log_flush_interval_messages` (Number) The number of messages accumulated on a log partition before messages are flushed to disk (Default: 9223372036854775807 (Long.MAX_VALUE)). Value must be between `1` and `9223372036854775807`. Example: `9223372036854775807`.
- `log_flush_interval_ms` (Number) The maximum time in ms that a message in any topic is kept in memory (page-cache) before flushed to disk. If not set, the value in `log.flush.scheduler.interval.ms` is used (Default: null). Maximum value: `9223372036854775807`.
- `log_index_interval_bytes` (Number) The interval with which Kafka adds an entry to the offset index (Default: 4096 bytes (4 kibibytes)). Maximum value: `104857600`. Example: `4096`.
- `log_index_size_max_bytes` (Number) The maximum size in bytes of the offset index (Default: 10485760 (10 mebibytes)). Value must be between `1048576` and `104857600`. Example: `10485760`.
- `log_local_retention_bytes` (Number) The maximum size of local log segments that can grow for a partition before it gets eligible for deletion. If set to `-2`, the value of `log.retention.bytes` is used. The effective value should always be less than or equal to `log.retention.bytes` value. (Default: `-2`). Maximum value: `9223372036854775807`.
- `log_local_retention_ms` (Number) The number of milliseconds to keep the local log segments before it gets eligible for deletion. If set to `-2`, the value of `log.retention.ms` is used. The effective value should always be less than or equal to `log.retention.ms` value. (Default: `-2`). Maximum value: `9223372036854775807`.
- `log_message_downconversion_enable` (Boolean) This configuration controls whether down-conversion of message formats is enabled to satisfy consume requests. (Default: true).
- `log_message_timestamp_after_max_ms` (Number) The maximum difference allowed between the timestamp when a broker receives a message and the timestamp specified in the message. If `message.timestamp.type=CreateTime`, a message will be rejected if the difference in timestamp exceeds this threshold. Applies only for messages with timestamps later than the broker's timestamp. (Default: 9223372036854775807 (Long.MAX_VALUE)). Maximum value: `9223372036854775807`.
- `log_message_timestamp_before_max_ms` (Number) The maximum difference allowed between the timestamp when a broker receives a message and the timestamp specified in the message. If `message.timestamp.type=CreateTime`, a message will be rejected if the difference in timestamp exceeds this threshold. Applies only for messages with timestamps earlier than the broker's timestamp. (Default: 9223372036854775807 (Long.MAX_VALUE)). Maximum value: `9223372036854775807`.
- `log_message_timestamp_difference_max_ms` (Number) The maximum difference allowed between the timestamp when a broker receives a message and the timestamp specified in the message (Default: 9223372036854775807 (Long.MAX_VALUE)). Maximum value: `9223372036854775807`.
- `log_message_timestamp_type` (String) Define whether the timestamp in the message is message create time or log append time. (Default: CreateTime). The possible values are `CreateTime` and `LogAppendTime`.
- `log_preallocate` (Boolean) Should pre allocate file when create new segment? (Default: false).
- `log_retention_bytes` (Number) The maximum size of the log before deleting messages (Default: `-1`). Maximum value: `9223372036854775807`.
- `log_retention_hours` (Number) The number of hours to keep a log file before deleting it. Use `-1` for unlimited retention or 1 or higher. Setting 0 is invalid and prevents Kafka from starting. (Default: 168 hours, or 1 week). Maximum value: `2147483647`.
- `log_retention_ms` (Number) The number of milliseconds to keep a log file before deleting it (in milliseconds), If not set, the value in `log.retention.minutes` is used. If set to `-1`, no time limit is applied. (Default: null, `log.retention.hours` applies). Maximum value: `9223372036854775807`.
- `log_roll_jitter_ms` (Number) The maximum jitter to subtract from logRollTimeMillis (in milliseconds). If not set, the value in `log.roll.jitter.hours` is used (Default: null). Maximum value: `9223372036854775807`.
- `log_roll_ms` (Number) The maximum time before a new log segment is rolled out (in milliseconds). (Default: null, `log.roll.hours` applies (Default: 168, 7 days)). Value must be between `1` and `9223372036854775807`.
- `log_segment_bytes` (Number) The maximum size of a single log file (Default: 1073741824 bytes (1 gibibyte)). Value must be between `10485760` and `1073741824`.
- `log_segment_delete_delay_ms` (Number) The amount of time to wait before deleting a file from the filesystem (Default: 60000 ms (1 minute)). Maximum value: `3600000`. Example: `60000`.
- `max_connections_per_ip` (Number) The maximum number of connections allowed from each ip address (Default: 2147483647). Value must be between `256` and `2147483647`.
- `max_incremental_fetch_session_cache_slots` (Number) The maximum number of incremental fetch sessions that the broker will maintain. (Default: 1000). Value must be between `1000` and `10000`. Example: `1000`.
- `message_max_bytes` (Number) The maximum size of message that the server can receive. (Default: 1048588 bytes (1 mebibyte + 12 bytes)). Maximum value: `100001200`. Example: `1048588`.
- `min_insync_replicas` (Number) When a producer sets acks to `all` (or `-1`), `min.insync.replicas` specifies the minimum number of replicas that must acknowledge a write for the write to be considered successful. (Default: 1). Value must be between `1` and `7`. Example: `1`.
- `num_partitions` (Number) Number of partitions for auto-created topics (Default: 1). Value must be between `1` and `1000`.
- `offsets_retention_minutes` (Number) Log retention window in minutes for offsets topic (Default: 10080 minutes (7 days)). Value must be between `1` and `2147483647`. Example: `10080`.
- `producer_purgatory_purge_interval_requests` (Number) The purge interval (in number of requests) of the producer request purgatory (Default: 1000). Value must be between `10` and `10000`.
- `replica_fetch_max_bytes` (Number) The number of bytes of messages to attempt to fetch for each partition . This is not an absolute maximum, if the first record batch in the first non-empty partition of the fetch is larger than this value, the record batch will still be returned to ensure that progress can be made. (Default: 1048576 bytes (1 mebibytes)). Value must be between `1048576` and `104857600`.
- `replica_fetch_response_max_bytes` (Number) Maximum bytes expected for the entire fetch response. Records are fetched in batches, and if the first record batch in the first non-empty partition of the fetch is larger than this value, the record batch will still be returned to ensure that progress can be made. As such, this is not an absolute maximum. (Default: 10485760 bytes (10 mebibytes)). Value must be between `10485760` and `1048576000`.
- `sasl_oauthbearer_allow_unverified_audience` (Boolean) Accept tokens whatever their audience when `sasl_oauthbearer_expected_audience` is not set. Either this or `sasl_oauthbearer_expected_audience` is required when `sasl_oauthbearer_jwks_endpoint_url` is set. Apache Kafka only has this option from version `4.4`: before that, the audience is not verified unless `sasl_oauthbearer_expected_audience` is set (Default: false).
- `sasl_oauthbearer_allow_unverified_issuer` (Boolean) Accept tokens whatever their issuer when `sasl_oauthbearer_expected_issuer` is not set. Either this or `sasl_oauthbearer_expected_issuer` is required when `sasl_oauthbearer_jwks_endpoint_url` is set. Apache Kafka only has this option from version `4.4`: before that, the issuer is not verified unless `sasl_oauthbearer_expected_issuer` is set (Default: false).
- `sasl_oauthbearer_expected_audience` (String) The comma-delimited setting for the broker to use to verify that the JWT was issued for one of the expected audiences. Maximum length: `128`. Must match pattern: `^[^\r\n]*$`.
- `sasl_oauthbearer_expected_issuer` (String) The broker uses this setting to verify that the JWT was created by the expected issuer. Maximum length: `128`. Must match pattern: `^[^\r\n]*$`.
- `sasl_oauthbearer_jwks_endpoint_url` (String) OIDC JWKS endpoint URL. By setting this the SASL SSL OAuth2/OIDC authentication is enabled. See also other options for SASL OAuth2/OIDC. (Default: null). Maximum length: `2048`.
- `sasl_oauthbearer_sub_claim_name` (String) Name of the scope from which to extract the subject claim from the JWT.(Default: sub). Maximum length: `128`. Must match pattern: `^[^\r\n]*\S[^\r\n]*$`.
- `socket_request_max_bytes` (Number) The maximum number of bytes in a socket request (Default: 104857600 bytes). Value must be between `10485760` and `209715200`.
- `transaction_partition_verification_enable` (Boolean) Enable verification that checks that the partition has been added to the transaction before writing transactional records to the partition. (Default: true).
- `transaction_remove_expired_transaction_cleanup_interval_ms` (Number) The interval at which to remove transactions that have expired due to `transactional.id.expiration.ms` passing (Default: 3600000 ms (1 hour)). Value must be between `600000` and `3600000`. Example: `3600000`.
- `transaction_state_log_segment_bytes` (Number) The transaction topic segment bytes should be kept relatively small in order to facilitate faster log compaction and cache loads (Default: 104857600 bytes (100 mebibytes)). Value must be between `1048576` and `2147483647`. Example: `104857600`.

<a id="nestedblock--kafka_user_config--kafka--audit_log"></a>
### Nested Schema for `kafka_user_config.kafka.audit_log`

Optional:

- `aggregation_period_sec` (Number) Aggregation period in seconds over which audit log entries are batched before being emitted. Value must be between `1` and `1800`. The default value is `300`.
- `group_by` (String) Group audit log entries by user or by user and IP address. Only valid when `record_type` is `user_operations`. The possible values are `user` and `user_and_ip`. The default value is `user_and_ip`.
- `include_denials` (Boolean) Whether to include denied authorization attempts in the audit log. The default value is `false`.
- `record_type` (String) `user_operations` records individual Kafka API calls (produce, fetch, etc.). `user_activity` records higher-level user actions. The possible values are `user_activity` and `user_operations`. The default value is `user_operations`.



<a id="nestedblock--kafka_user_config--kafka_authentication_methods"></a>
### Nested Schema for `kafka_user_config.kafka_authentication_methods`

Optional:

- `certificate` (Boolean) Enable certificate/SSL authentication. The default value is `true`.
- `sasl` (Boolean) Enable SASL authentication. The default value is `false`.


<a id="nestedblock--kafka_user_config--kafka_connect_config"></a>
### Nested Schema for `kafka_user_config.kafka_connect_config`

Optional:

- `connector_client_config_override_policy` (String) Defines what client configurations can be overridden by the connector. Default is None. The possible values are `All` and `None`.
- `consumer_auto_offset_reset` (String) What to do when there is no initial offset in Kafka or if the current offset does not exist any more on the server. Default is earliest. The possible values are `earliest` and `latest`.
- `consumer_fetch_max_bytes` (Number) Records are fetched in batches by the consumer, and if the first record batch in the first non-empty partition of the fetch is larger than this value, the record batch will still be returned to ensure that the consumer can make progress. As such, this is not a absolute maximum. Value must be between `1048576` and `104857600`. Example: `52428800`.
- `consumer_isolation_level` (String) Transaction read isolation level. `read_uncommitted` is the default, but `read_committed` can be used if consume-exactly-once behavior is desired. The possible values are `read_committed` and `read_uncommitted`.
- `consumer_max_partition_fetch_bytes` (Number) Records are fetched in batches by the consumer.If the first record batch in the first non-empty partition of the fetch is larger than this limit, the batch will still be returned to ensure that the consumer can make progress. Value must be between `1048576` and `104857600`. Example: `1048576`.
- `consumer_max_poll_interval_ms` (Number) The maximum delay in milliseconds between invocations of poll() when using consumer group management (defaults to 300000). Value must be between `1` and `2147483647`.
- `consumer_max_poll_records` (Number) The maximum number of records returned in a single call to poll() (defaults to 500). Value must be between `1` and `10000`.
- `offset_flush_interval_ms` (Number) The interval at which to try committing offsets for tasks (defaults to 60000). Value must be between `1` and `100000000`.
- `offset_flush_timeout_ms` (Number) Maximum number of milliseconds to wait for records to flush and partition offset data to be committed to offset storage before cancelling the process and restoring the offset data to be committed in a future attempt (defaults to 5000). Value must be between `1` and `2147483647`.
- `prefer_ipv6_address_enable` (Boolean) When enabled, connectors will automatically resolve IPv6 addresses from external server names configured with dual-stack. The default value is `false`.
- `producer_batch_size` (Number) This setting gives the upper bound of the batch size to be sent. If there are fewer than this many bytes accumulated for this partition, the producer will `linger` for the `linger.ms` time waiting for more records to show up. A batch size of zero will disable batching entirely (defaults to 16384). Maximum value: `5242880`.
- `producer_buffer_memory` (Number) The total bytes of memory the producer can use to buffer records waiting to be sent to the broker (defaults to 33554432). Value must be between `5242880` and `134217728`.
- `producer_compression_type` (String) Specify the default compression type for producers. This configuration accepts the standard compression codecs (`gzip`, `snappy`, `lz4`, `zstd`). It additionally accepts `none` which is the default and equivalent to no compression. The possible values are `gzip`, `lz4`, `none`, `snappy` and `zstd`.
- `producer_linger_ms` (Number) This setting gives the upper bound on the delay for batching: once there is `batch.size` worth of records for a partition it will be sent immediately regardless of this setting, however if there are fewer than this many bytes accumulated for this partition the producer will `linger` for the specified time waiting for more records to show up. Defaults to 0. Maximum value: `5000`.
- `producer_max_request_size` (Number) This setting will limit the number of record batches the producer will send in a single request to avoid sending huge requests. Value must be between `131072` and `67108864`. Example: `1048576`.
- `scheduled_rebalance_max_delay_ms` (Number) The maximum delay that is scheduled in order to wait for the return of one or more departed workers before rebalancing and reassigning their connectors and tasks to the group. During this period the connectors and tasks of the departed workers remain unassigned. Defaults to 5 minutes. Maximum value: `600000`.
- `session_timeout_ms` (Number) The timeout in milliseconds used to detect failures when using Kafka’s group management facilities (defaults to 10000). Value must be between `1` and `2147483647`.


<a id="nestedblock--kafka_user_config--kafka_connect_plugin_versions"></a>
### Nested Schema for `kafka_user_config.kafka_connect_plugin_versions`

Required:

- `plugin_name` (String) The name of the plugin. Maximum length: `128`. Must match pattern: `^[^\r\n]*$`. Example: `debezium-connector`.
- `version` (String) The version of the plugin. Maximum length: `128`. Must match pattern: `^[^\r\n]*$`. Example: `2.5.0`.


<a id="nestedblock--kafka_user_config--kafka_connect_secret_providers"></a>
### Nested Schema for `kafka_user_config.kafka_connect_secret_providers`

Required:

- `name` (String) Name of the secret provider. Used to reference secrets in connector config. Must match pattern: `^[A-Za-z0-9_-]+$`.

Optional:

- `aws` (Block List, Max: 1) AWS secret provider configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_secret_providers--aws))
- `azure` (Block List, Max: 1) Azure KeyVault secret provider configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_secret_providers--azure))
- `env` (Block List, Max: 1) ENV secret provider configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_secret_providers--env))
- `vault` (Block List, Max: 1) Vault secret provider configuration (see [below for nested schema](#nestedblock--kafka_user_config--kafka_connect_secret_providers--vault))

<a id="nestedblock--kafka_user_config--kafka_connect_secret_providers--aws"></a>
### Nested Schema for `kafka_user_config.kafka_connect_secret_providers.aws`

Required:

- `auth_method` (String) Auth method of the vault secret provider. The possible value is `credentials`.
- `region` (String) Region used to lookup secrets with AWS SecretManager. Maximum length: `64`.

Optional:

- `access_key` (String) Access key used to authenticate with aws. Maximum length: `128`.
- `secret_key` (String, Sensitive) Secret key used to authenticate with aws. Maximum length: `128`.


<a id="nestedblock--kafka_user_config--kafka_connect_secret_providers--azure"></a>
### Nested Schema for `kafka_user_config.kafka_connect_secret_providers.azure`

Required:

- `auth_method` (String) Auth method of the Azure KeyVault secret provider. The possible value is `credentials`.

Optional:

- `client_id` (String) Azure client ID for the service principal. Maximum length: `128`.
- `secret` (String, Sensitive) Azure client secret for the service principal. Maximum length: `256`.
- `tenant_id` (String) Azure tenant ID for the service principal. Maximum length: `128`.


<a id="nestedblock--kafka_user_config--kafka_connect_secret_providers--env"></a>
### Nested Schema for `kafka_user_config.kafka_connect_secret_providers.env`

Required:

- `secrets` (Map of String, Sensitive) Key/value map of secrets for ENV secret provider.


<a id="nestedblock--kafka_user_config--kafka_connect_secret_providers--vault"></a>
### Nested Schema for `kafka_user_config.kafka_connect_secret_providers.vault`

Required:

- `address` (String) Address of the Vault server. Length must be between `1` and `65536`.
- `auth_method` (String) Auth method of the vault secret provider. The possible value is `token`.

Optional:

- `engine_version` (Number) KV Secrets Engine version of the Vault server instance. The possible values are `1` and `2`.
- `prefix_path_depth` (Number) Prefix path depth of the secrets Engine. Default is 1. If the secrets engine path has more than one segment it has to be increased to the number of segments.
- `server_pem` (String) PEM encoded certificate of the Vault server. Required if the vault server uses a self-signed certificate. Maximum length: `4096`.
- `token` (String, Sensitive) Token used to authenticate with vault and auth method `token`. Maximum length: `256`.



<a id="nestedblock--kafka_user_config--kafka_diskless"></a>
### Nested Schema for `kafka_user_config.kafka_diskless`

Required:

- `enabled` (Boolean) Whether to enable the Diskless functionality.

Optional:

- `auto_diskless_topic_regexes` (List of String) The regexes of topics to auto enable diskless. Topics matching any of the regexes will be created as diskless topics.


<a id="nestedblock--kafka_user_config--kafka_lag_predictor"></a>
### Nested Schema for `kafka_user_config.kafka_lag_predictor`

Optional:

- `enabled` (Boolean) Kafka lag predictor emits metrics of predicted time lag of consumer groups to catch the latest produced offset. Metric data scraping requires the Prometheus integration for Kafka service. The default value is `false`.
- `group_filters` (List of String) Filter consumer groups by the pattern.If configuration is not set or has an empty value no filtering is applied and all consumer groups are included in lag prediction.If one of the patterns matches consumer group name the consumer group is included in lag prediction.
- `topics` (List of String) Include only topics matched by a pattern.If configuration is not set or has an empty value all topics are included in lag prediction. If one of the patterns matches topic name the topic is included in lag prediction.


<a id="nestedblock--kafka_user_config--kafka_rest_config"></a>
### Nested Schema for `kafka_user_config.kafka_rest_config`

Optional:

- `consumer_enable_auto_commit` (Boolean) If true the consumer's offset will be periodically committed to Kafka in the background. The default value is `true`.
- `consumer_idle_disconnect_timeout` (Number) Specifies the maximum duration (in seconds) a client can remain idle before it is deleted. If a consumer is inactive, it will exit the consumer group, and its state will be discarded. A value of 0 (default) indicates that the consumer will not be disconnected automatically due to inactivity. Maximum value: `2147483647`. The default value is `0`.
- `consumer_request_max_bytes` (Number) Maximum number of bytes in unencoded message keys and values by a single request. Maximum value: `671088640`. The default value is `67108864`.
- `consumer_request_timeout_ms` (Number) The maximum total time to wait for messages for a request if the maximum number of messages has not yet been reached. The possible values are `1000`, `15000` and `30000`. Value must be between `1000` and `30000`. The default value is `1000`.
- `name_strategy` (String) Name strategy to use when selecting subject for storing schemas. The possible values are `record_name`, `topic_name` and `topic_record_name`. The default value is `topic_name`.
- `name_strategy_validation` (Boolean) If true, validate that given schema is registered under expected subject name by the used name strategy when producing messages. The default value is `true`.
- `producer_acks` (String) The number of acknowledgments the producer requires the leader to have received before considering a request complete. If set to `all` or `-1`, the leader will wait for the full set of in-sync replicas to acknowledge the record. The possible values are `-1`, `0`, `1` and `all`. The default value is `1`.
- `producer_compression_type` (String) Specify the default compression type for producers. This configuration accepts the standard compression codecs (`gzip`, `snappy`, `lz4`, `zstd`). It additionally accepts `none` which is the default and equivalent to no compression. The possible values are `gzip`, `lz4`, `none`, `snappy` and `zstd`.
- `producer_linger_ms` (Number) Wait for up to the given delay to allow batching records together. Maximum value: `5000`. The default value is `0`.
- `producer_max_request_size` (Number) The maximum size of a request in bytes. Note that Kafka broker can also cap the record batch size. Maximum value: `2147483647`. The default value is `1048576`.
- `simpleconsumer_pool_size_max` (Number) Maximum number of SimpleConsumers that can be instantiated per broker. Value must be between `10` and `250`. The default value is `25`.


<a id="nestedblock--kafka_user_config--kafka_sasl_mechanisms"></a>
### Nested Schema for `kafka_user_config.kafka_sasl_mechanisms`

Optional:

- `plain` (Boolean) Enable PLAIN mechanism. The default value is `true`.
- `scram_sha_256` (Boolean) Enable SCRAM-SHA-256 mechanism. The default value is `true`.
- `scram_sha_512` (Boolean) Enable SCRAM-SHA-512 mechanism. The default value is `true`.


<a id="nestedblock--kafka_user_config--private_access"></a>
### Nested Schema for `kafka_user_config.private_access`

Optional:

- `kafka` (Boolean) Allow clients to connect to kafka with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `kafka_connect` (Boolean) Allow clients to connect to `kafka_connect` with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `kafka_rest` (Boolean) Allow clients to connect to `kafka_rest` with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `prometheus` (Boolean) Allow clients to connect to prometheus with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `schema_registry` (Boolean) Allow clients to connect to `schema_registry` with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.


<a id="nestedblock--kafka_user_config--privatelink_access"></a>
### Nested Schema for `kafka_user_config.privatelink_access`

Optional:

- `jolokia` (Boolean) Enable jolokia.
- `kafka` (Boolean) Enable kafka.
- `kafka_connect` (Boolean) Enable `kafka_connect`.
- `kafka_rest` (Boolean) Enable `kafka_rest`.
- `prometheus` (Boolean) Enable prometheus.
- `schema_registry` (Boolean) Enable `schema_registry`.


<a id="nestedblock--kafka_user_config--public_access"></a>
### Nested Schema for `kafka_user_config.public_access`

Optional:

- `kafka` (Boolean) Allow clients to connect to kafka from the public internet for service nodes that are in a project VPC or another type of private network.
- `kafka_connect` (Boolean) Allow clients to connect to `kafka_connect` from the public internet for service nodes that are in a project VPC or another type of private network.
- `kafka_rest` (Boolean) Allow clients to connect to `kafka_rest` from the public internet for service nodes that are in a project VPC or another type of private network.
- `prometheus` (Boolean) Allow clients to connect to prometheus from the public internet for service nodes that are in a project VPC or another type of private network.
- `schema_registry` (Boolean) Allow clients to connect to `schema_registry` from the public internet for service nodes that are in a project VPC or another type of private network.


<a id="nestedblock--kafka_user_config--schema_registry_config"></a>
### Nested Schema for `kafka_user_config.schema_registry_config`

Optional:

- `leader_eligibility` (Boolean) If true, Karapace / Schema Registry on the service nodes can participate in leader election. It might be needed to disable this when the schemas topic is replicated to a secondary cluster and Karapace / Schema Registry there must not participate in leader election. Defaults to `true`.
- `retriable_errors_silenced` (Boolean) If enabled, kafka errors which can be retried or custom errors specified for the service will not be raised, instead, a warning log is emitted. This will denoise issue tracking systems, i.e. sentry. Defaults to `true`.
- `sasl_oauthbearer_authentication_enabled` (Boolean) If enabled, the Schema Registry validates OAuth 2.0/OIDC JWT bearer tokens. Requires `sasl_oauthbearer_jwks_endpoint_url`, `sasl_oauthbearer_expected_issuer`, and `sasl_oauthbearer_expected_audience` under `kafka`. Defaults to `false`.
- `sasl_oauthbearer_authorization_enabled` (Boolean) If enabled, the Schema Registry enforces role-based authorization using the JWT roles claim. It also enables `sasl_oauthbearer_authentication_enabled` if it isn't already enabled. Authorization requires authentication. Defaults to `false`.
- `sasl_oauthbearer_method_roles` (String) Maps HTTP methods to allowed roles. Use a JSON object with `GET`, `POST`, `PUT`, and `DELETE` keys mapped to arrays of roles. Role names use the `karapace.` prefix. Example: `{"GET": ["karapace.schema:read"], "POST": [], "PUT": [], "DELETE": []}`. Maximum length: `4096`. Example: `{"GET":["karapace.schema:read"],"POST":[],"PUT":[],"DELETE":[]}`.
- `sasl_oauthbearer_roles_claim_path` (String) The JSON path the Schema Registry uses to find the roles claim in the JWT. Defaults to `resource_access.karapace.roles`. Maximum length: `128`. Must match pattern: `^[^\r\n]*\S[^\r\n]*$`.
- `schema_reader_strict_mode` (Boolean) If enabled, causes the Karapace schema-registry service to shutdown when there are invalid schema records in the `_schemas` topic. Defaults to `false`.
- `topic_name` (String) The durable single partition topic that acts as the durable log for the data. This topic must be compacted to avoid losing data due to retention policy. Please note that changing this configuration in an existing Schema Registry / Karapace setup leads to previous schemas being inaccessible, data encoded with them potentially unreadable and schema ID sequence put out of order. It's only possible to do the switch while Schema Registry / Karapace is disabled. Defaults to `_schemas`. Length must be between `1` and `249`.


<a id="nestedblock--kafka_user_config--single_zone"></a>
### Nested Schema for `kafka_user_config.single_zone`

Optional:

- `availability_zone` (String) The availability zone to use for the service. This is only used when enabled is set to true. If not set the service will be allocated in random AZ.The AZ is not guaranteed, and the service may be allocated in a different AZ if the selected AZ is not available. Zones will not be validated and invalid zones will be ignored, falling back to random AZ selection. Common availability zones include: AWS (euc1-az1, euc1-az2, euc1-az3), GCP (europe-west1-a, europe-west1-b, europe-west1-c), Azure (germanywestcentral/1, germanywestcentral/2, germanywestcentral/3). Maximum length: `40`. Example: `euc1-az1`.
- `enabled` (Boolean) Whether to allocate nodes on the same Availability Zone or spread across zones available. By default service nodes are spread across different AZs. The single AZ support is best-effort and may temporarily allocate nodes in different AZs e.g. in case of capacity limitations in one AZ.


<a id="nestedblock--kafka_user_config--tiered_storage"></a>
### Nested Schema for `kafka_user_config.tiered_storage`

Optional:

- `enabled` (Boolean) Whether to enable the tiered storage functionality.



<a id="nestedblock--service_integrations"></a>
### Nested Schema for `service_integrations`

Required:

- `integration_type` (String) Type of the service integration.
- `source_service_name` (String) Name of the source service.


<a id="nestedblock--tag"></a>
### Nested Schema for `tag`

Required:

- `key` (String) Service tag key.
- `value` (String) Service tag value.


<a id="nestedblock--tech_emails"></a>
### Nested Schema for `tech_emails`

Required:

- `email` (String) An email address to contact for technical issues. Maximum length: `254`.


<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `create` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).
- `default` (String, Deprecated) Timeout for all operations. Deprecated, use operation-specific timeouts instead.
- `delete` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Setting a timeout for a Delete operation is only applicable if changes are saved into state before the destroy operation occurs.
- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours). Read operations occur during any refresh or planning operation when refresh is enabled.
- `update` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).


<a id="nestedatt--components"></a>
### Nested Schema for `components`

Read-Only:

- `component` (String) Service component name.
- `connection_uri` (String) Connection info for connecting to the service component. This is a combination of host and port.
- `host` (String) Host name for connecting to the service component.
- `kafka_authentication_method` (String) Kafka authentication method. This is a value specific to the `kafka` service component. The possible values are `certificate` and `sasl`.
- `kafka_ssl_ca` (String) Kafka certificate used. The possible values are `letsencrypt` and `project_ca`.
- `port` (Number) Port number for connecting to the service component.
- `privatelink_connection_id` (String) Privatelink connection ID.
- `route` (String) Network access route. The possible values are `dynamic`, `private`, `privatelink` and `public`.
- `ssl` (Boolean) Whether the endpoint is encrypted or accepts plaintext. By default endpoints are always encrypted and this property is only included for service components they may disable encryption.
- `usage` (String) DNS usage name. The possible values are `disaster_recovery`, `ha_replica`, `node`, `primary`, `replica` and `shard`.


<a id="nestedatt--kafka"></a>
### Nested Schema for `kafka`

Read-Only:

- `access_cert` (String, Sensitive) The Kafka client certificate.
- `access_key` (String, Sensitive) The Kafka client certificate key.
- `connect_uri` (String, Sensitive) The Kafka Connect URI.
- `rest_uri` (String, Sensitive) The Kafka REST URI.
- `schema_registry_uri` (String, Sensitive) The Schema Registry URI.
- `uris` (List of String, Sensitive) Kafka server URIs.

## Import

Import is supported using the following syntax:

```shell
terraform import aiven_kafka.example PROJECT/SERVICE_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_kafka.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
  }
}
```
