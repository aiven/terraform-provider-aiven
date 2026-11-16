---
page_title: "aiven_opensearch Data Source - terraform-provider-aiven"
subcategory: ""
description: |-
  Gets information about an Aiven for OpenSearch® service.
---

# aiven_opensearch (Data Source)

Gets information about an Aiven for OpenSearch® service.

## Example Usage

```terraform
data "aiven_opensearch" "example" {
  project      = "my-project"
  service_name = "my-opensearch"

  /* COMPUTED FIELDS
  additional_disk_space = "30GiB"
  cloud_name            = "google-europe-west1"
  components {
    privatelink_connection_id   = "foo"
    component                   = "foo"
    connection_uri              = "foo"
    host                        = "foo"
    kafka_authentication_method = "certificate"
    kafka_ssl_ca                = "letsencrypt"
    port                        = 42
    route                       = "dynamic"
    ssl                         = true
    usage                       = "disaster_recovery"
  }
  disk_space_cap             = "foo"
  disk_space_default         = "foo"
  disk_space_step            = "foo"
  disk_space_used            = "foo"
  maintenance_window_dow     = "monday"
  maintenance_window_enabled = true
  maintenance_window_time    = "10:00:00"
  opensearch {
    opensearch_dashboards_uri = "foo"
    password                  = "password123"
    uris                      = ["foo"]
    username                  = "foo"
  }
  plan             = "startup-4"
  service_host     = "foo"
  service_password = "password123"
  service_port     = 42
  service_type     = "opensearch"
  service_uri      = "foo"
  service_username = "foo"
  state            = "POWEROFF"
  tag {
    key   = "foo"
    value = "foo"
  }
  tech_emails {
    email = "jane@example.com"
  }
  termination_protection = false
  */
}
```

## Schema

### Required

- `project` (String) The name of the project this resource belongs to.
- `service_name` (String) Specifies the actual name of the service. The name cannot be changed later without destroying and re-creating the service so name should be picked based on intended service usage rather than current attributes.

### Optional

- `timeouts` (Block, Optional) (see [below for nested schema](#nestedblock--timeouts))

### Read-Only

- `additional_disk_space` (String) Add [disk storage](https://aiven.io/docs/platform/howto/add-storage-space) to the default disk space defined by the `plan`. The increment size depends on the service type, cloud provider and plan; see the `disk_space_step` attribute for the value that applies to your service. The maximum value also depends on the service type and cloud provider. Removing additional storage causes the service nodes to go through a rolling restart, and there might be a short downtime for services without an autoscaler integration or high availability capabilities. The field can be safely removed when autoscaler is enabled without causing any changes. The field conflicts with `disk_space`.
- `cloud_name` (String) The cloud provider and region the service is hosted in. The format is `provider-region`, for example: `google-europe-west1`. The [available cloud regions](https://aiven.io/docs/platform/reference/list_of_clouds) can differ per project and service. Changing this value [migrates the service to another cloud provider or region](https://aiven.io/docs/platform/howto/migrate-services-cloud-region). The migration runs in the background and includes a DNS update to redirect traffic to the new region. Most services experience no downtime, but some databases may have a brief interruption during DNS propagation.
- `cmk_id` (String) UUID of the Customer Managed Key (CMK) used to apply [bring your own key (BYOK) encryption](https://aiven.io/docs/platform/howto/bring-your-own-key) to this service's data at rest. You can register a CMK for an Aiven project using the `aiven_cmk` resource. Removing this attribute doesn't remove the CMK association. To remove it from this service, set this attribute to the all-zero UUID `00000000-0000-0000-0000-000000000000`.
- `components` (Block List) Service component information objects (see [below for nested schema](#nestedblock--components))
- `disk_space` (String) Service disk space to set. Possible values depend on the service type, the cloud provider and the project. Reducing will result in the service rebalancing. The field conflicts with `additional_disk_space`.
- `disk_space_cap` (String) The maximum disk space of the service, possible values depend on the service type, the cloud provider and the project.
- `disk_space_default` (String) The default disk space of the service, possible values depend on the service type, the cloud provider and the project. Its also the minimum value for `disk_space`.
- `disk_space_step` (String) The default disk space step of the service, possible values depend on the service type, the cloud provider and the project. `disk_space` needs to increment from `disk_space_default` by increments of this size.
- `disk_space_used` (String) The disk space that the service is currently using. This is the sum of the `plan` default disk space and `additional_disk_space` in human-readable format (for example: `90GiB`).
- `id` (String) Resource ID composed as: `project/service_name`.
- `maintenance_window_dow` (String) Day of week when maintenance operations should be performed. One monday, tuesday, wednesday, etc. The possible values are `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday` and `sunday`.
- `maintenance_window_enabled` (Boolean) Indicates whether the maintenance window is currently enabled for this service.
- `maintenance_window_time` (String) Time of day when maintenance operations should be performed. UTC time in HH:mm:ss format.
- `opensearch` (Block List, Sensitive) Values provided by the OpenSearch server (see [below for nested schema](#nestedblock--opensearch))
- `opensearch_user_config` (Block List) Opensearch user configurable settings. **Warning:** There's no way to reset advanced configuration options to default. Options that you add cannot be removed later (see [below for nested schema](#nestedblock--opensearch_user_config))
- `plan` (String) Plans define the computing resources allocated for the service. The plan names lowercase alphanumeric values in the format `TIER-MEMORY`, for example: `business-8` or `startup-32`. The available options can be seen on the [Aiven pricing page](https://aiven.io/pricing). Kafka Classic plan names are shown in the [Aiven Console](https://console.aiven.io). When changing to a smaller plan, the new plan must have enough disk space to store all current data. Switching to a plan with fewer nodes is not supported for all services.
- `project_vpc_id` (String) Specifies the VPC the service should run in. If the value is not set, the service runs on the Public Internet. When set, the value should be given as a reference to set up dependencies correctly, and the VPC must be in the same cloud and region as the service itself. The service can be freely moved to and from VPC after creation, but doing so triggers migration to new servers, so the operation can take a significant amount of time to complete if the service has a lot of data.
- `service_host` (String) The hostname of the service.
- `service_integrations` (Block Set) Service integrations to specify when creating a service. Not applied after initial service creation (see [below for nested schema](#nestedblock--service_integrations))
- `service_password` (String, Sensitive) Password used for connecting to the service, if applicable.
- `service_port` (Number) The port of the service.
- `service_type` (String) Aiven internal service type code.
- `service_uri` (String, Sensitive) URI for connecting to the service. Service specific info is under "kafka", "pg", etc.
- `service_username` (String) Username used for connecting to the service, if applicable.
- `state` (String) Service state. Services cannot be powered on or off with Terraform. To power a service on or off, [use the Aiven Console or Aiven CLI](https://aiven.io/docs/platform/concepts/service-power-cycle). The possible values are `POWEROFF`, `REBALANCING`, `REBUILDING` and `RUNNING`.
- `static_ips` (Set of String) Static IPs that are going to be associated with this service. Please assign a value using the `toset` function. Once a static ip resource is in the `assigned` state it cannot be unbound from the node again. The default value is `[]`.
- `tag` (Block Set) Tags are key-value pairs that allow you to categorize services (see [below for nested schema](#nestedblock--tag))
- `tech_emails` (Block Set) The email addresses for [service contacts](https://aiven.io/docs/platform/howto/technical-emails), who will receive important alerts and updates about this service. You can also set email contacts at the project level (see [below for nested schema](#nestedblock--tech_emails))
- `termination_protection` (Boolean) Prevents the service from being deleted. It is recommended to set this to `true` for all production services to prevent unintentional service deletion. This does not shield against deleting databases or topics but for services with backups much of the content can at least be restored from backup in case accidental deletion is done. The default value is `false`.

<a id="nestedblock--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `read` (String) A string that can be [parsed as a duration](https://pkg.go.dev/time#ParseDuration) consisting of numbers and unit suffixes, such as "30s" or "2h45m". Valid time units are "s" (seconds), "m" (minutes), "h" (hours).


<a id="nestedblock--components"></a>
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


<a id="nestedblock--opensearch"></a>
### Nested Schema for `opensearch`

Read-Only:

- `kibana_uri` (String, Sensitive, Deprecated) URI for Kibana dashboard frontend. **Deprecated**: This field was added by mistake and has never worked. It will be removed in future versions.
- `opensearch_dashboards_uri` (String, Sensitive) URI for OpenSearch dashboard frontend.
- `password` (String, Sensitive) OpenSearch password.
- `uris` (List of String, Sensitive) OpenSearch server URIs.
- `username` (String, Sensitive) OpenSearch username.


<a id="nestedblock--opensearch_user_config"></a>
### Nested Schema for `opensearch_user_config`

Read-Only:

- `additional_backup_regions` (List of String) Additional Cloud Regions for Backup Replication.
- `azure_migration` (Block List) Azure migration settings (see [below for nested schema](#nestedblock--opensearch_user_config--azure_migration))
- `custom_domain` (String) Serve the web frontend using a custom CNAME pointing to the Aiven DNS name. When you set a custom domain for a service deployed in a VPC, the service certificate is only created for the `public-*` hostname and the custom domain. Example: `grafana.example.org`.
- `custom_keystores` (Block List) Allow to register custom keystores in OpenSearch (see [below for nested schema](#nestedblock--opensearch_user_config--custom_keystores))
- `custom_repos` (Block List) Allow to register object storage repositories in OpenSearch (see [below for nested schema](#nestedblock--opensearch_user_config--custom_repos))
- `disable_replication_factor_adjustment` (Boolean) Disable automatic replication factor adjustment for multi-node services. By default, Aiven ensures all indexes are replicated at least to two nodes. Note: Due to potential data loss in case of losing a service node, this setting can not be activated unless specifically allowed for the project.
- `gcs_migration` (Block List) Google Cloud Storage migration settings (see [below for nested schema](#nestedblock--opensearch_user_config--gcs_migration))
- `index_patterns` (Block List) Index patterns (see [below for nested schema](#nestedblock--opensearch_user_config--index_patterns))
- `index_rollup` (Block List) Index rollup settings (see [below for nested schema](#nestedblock--opensearch_user_config--index_rollup))
- `index_template` (Block List) Template settings for all new indexes (see [below for nested schema](#nestedblock--opensearch_user_config--index_template))
- `ip_filter` (Set of String, Deprecated) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter_object` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]`. **Deprecated**: Deprecated. Use `ip_filter_string` instead.
- `ip_filter_object` (Block Set) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]` (see [below for nested schema](#nestedblock--opensearch_user_config--ip_filter_object))
- `ip_filter_string` (Set of String) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_object`. The default value is `[0.0.0.0/0 ::/0]`.
- `jwt` (Block List) OpenSearch JWT Configuration (see [below for nested schema](#nestedblock--opensearch_user_config--jwt))
- `keep_index_refresh_interval` (Boolean) Aiven automation resets `index.refresh_interval` to default value for every index to be sure that indices are always visible to search. If it doesn't fit your case, you can disable this by setting up this flag to true.
- `max_index_count` (Number, Deprecated) Maximum index count. The default value is `0`. **Deprecated**: Use `index_patterns` instead.
- `openid` (Block List) OpenSearch OpenID Connect Configuration (see [below for nested schema](#nestedblock--opensearch_user_config--openid))
- `opensearch` (Block List) OpenSearch settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch))
- `opensearch_dashboards` (Block List) OpenSearch Dashboards settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch_dashboards))
- `opensearch_version` (String) OpenSearch version. The possible values are `1`, `2`, `2.19`, `3.10`, `3.3`, `3.6` and `3.8`.
- `private_access` (Block List) Allow access to selected service ports from private networks (see [below for nested schema](#nestedblock--opensearch_user_config--private_access))
- `privatelink_access` (Block List) Allow access to selected service components through Privatelink (see [below for nested schema](#nestedblock--opensearch_user_config--privatelink_access))
- `project_to_fork_from` (String) Name of another project to fork a service from. This has effect only when a new service is being created. Example: `anotherprojectname`.
- `public_access` (Block List) Allow access to selected service ports from the public Internet (see [below for nested schema](#nestedblock--opensearch_user_config--public_access))
- `recovery_basebackup_name` (String) Name of the basebackup to restore in forked service. Example: `backup-20191112t091354293891z`.
- `s3_migration` (Block List) AWS S3 / AWS S3 compatible migration settings (see [below for nested schema](#nestedblock--opensearch_user_config--s3_migration))
- `saml` (Block List) OpenSearch SAML configuration (see [below for nested schema](#nestedblock--opensearch_user_config--saml))
- `service_log` (Boolean) Store logs for the service so that they are available in the HTTP API and console.
- `service_to_fork_from` (String) Name of another service to fork from. This has effect only when a new service is being created. Example: `anotherservicename`.
- `static_ips` (Boolean) Use static public IP addresses.

<a id="nestedblock--opensearch_user_config--azure_migration"></a>
### Nested Schema for `opensearch_user_config.azure_migration`

Read-Only:

- `account` (String) Account name.
- `base_path` (String) The path to the repository data within its container. The value of this setting should not start or end with a /.
- `chunk_size` (String) Big files can be broken down into chunks during snapshotting if needed. Should be the same as for the 3rd party repository.
- `compress` (Boolean) When set to true metadata files are stored in compressed format.
- `container` (String) Azure container name.
- `endpoint_suffix` (String) Defines the DNS suffix for Azure Storage endpoints.
- `include_aliases` (Boolean) Whether to restore aliases alongside their associated indexes. Default is true.
- `indices` (String) A comma-delimited list of indices to restore from the snapshot. Multi-index syntax is supported. Example: `metrics*,logs*,data-20240823`.
- `key` (String, Sensitive) Azure account secret key. One of key or `sas_token` should be specified.
- `max_restore_bytes_per_sec` (String) Throttles the restore rate per node. Defaults to unlimited. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `max_snapshot_bytes_per_sec` (String) Throttles the snapshot rate per node. Defaults to 40mb. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `readonly` (Boolean) Whether the repository is read-only. The default value is `true`.
- `restore_global_state` (Boolean) If true, restore the cluster state. Defaults to false.
- `sas_token` (String, Sensitive) A shared access signatures (SAS) token. One of key or `sas_token` should be specified.
- `snapshot_name` (String) The snapshot name to restore from.


<a id="nestedblock--opensearch_user_config--custom_keystores"></a>
### Nested Schema for `opensearch_user_config.custom_keystores`

Read-Only:

- `name` (String)
- `settings` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--custom_keystores--settings))
- `type` (String) The possible values are `azure`, `gcs` and `s3`.

<a id="nestedblock--opensearch_user_config--custom_keystores--settings"></a>
### Nested Schema for `opensearch_user_config.custom_keystores.settings`

Has the attributes of exactly one of the variants below.

**Variant 1**

Read-Only:

- `account` (String) Account name.
- `key` (String, Sensitive) Azure account secret key. One of key or `sas_token` should be specified.
- `sas_token` (String, Sensitive) A shared access signatures (SAS) token. One of key or `sas_token` should be specified.

**Variant 2**

Read-Only:

- `credentials` (Block List, Sensitive) Google service account credentials map (see [below for nested schema](#nestedblock--opensearch_user_config--custom_keystores--settings--credentials))

**Variant 3**

Read-Only:

- `access_key` (String) AWS Access key.
- `secret_key` (String, Sensitive) AWS secret key.

<a id="nestedblock--opensearch_user_config--custom_keystores--settings--credentials"></a>
### Nested Schema for `opensearch_user_config.custom_keystores.settings.credentials`

Read-Only:

- `auth_provider_x509_cert_url` (String, Sensitive) The certificate service of Google. Example: `https://www.googleapis.com/oauth2/v1/certs`.
- `auth_uri` (String, Sensitive) The authentication endpoint of Google. Example: `https://accounts.google.com/o/oauth2/auth`.
- `client_email` (String, Sensitive) Email of the service account. Example: `my-service-account@some-my-project.iam.gserviceaccount.com`.
- `client_id` (String, Sensitive) Numeric client id for this service account. Example: `103654484443722885992`.
- `client_x509_cert_url` (String, Sensitive) Certificate URL for your service account. Example: `https://www.googleapis.com/robot/v1/metadata/x509/my-service-account%40some-my-project.iam.gserviceaccount.com`.
- `hmac_access_id` (String, Sensitive) The access ID for HMAC authentication with Google Cloud Storage.
- `hmac_secret` (String, Sensitive) The secret key for HMAC authentication with Google Cloud Storage.
- `private_key` (String, Sensitive) PEM-encoded private key. Example: `-----BEGIN PRIVATE KEY-----
...
-----END PRIVATE KEY-----
`.
- `private_key_id` (String, Sensitive) Hexadecimal ID number of your private key. Example: `5fdeb02a11ddf081930ac3ac60bf376a0aef8fad`.
- `project_id` (String, Sensitive) Gcloud project id. Example: `some-my-project`.
- `token_uri` (String, Sensitive) The token lease endpoint of Google. Example: `https://accounts.google.com/o/oauth2/token`.
- `type` (String, Sensitive) Always `service_account` for credentials created in Gcloud console or CLI. Example: `service_account`.
- `universe_domain` (String, Sensitive) The universe domain. The default universe domain is `googleapis.com`. Example: `{"universe_domain": "googleapis.com", ...`.




<a id="nestedblock--opensearch_user_config--custom_repos"></a>
### Nested Schema for `opensearch_user_config.custom_repos`

Read-Only:

- `name` (String)
- `settings` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--custom_repos--settings))
- `type` (String) The possible values are `azure`, `gcs` and `s3`.

<a id="nestedblock--opensearch_user_config--custom_repos--settings"></a>
### Nested Schema for `opensearch_user_config.custom_repos.settings`

Read-Only:

- `base_path` (String) The path to the repository data within its container. The value of this setting should not start or end with a /.
- `chunk_size` (String) Big files can be broken down into chunks during snapshotting if needed. Should be the same as for the 3rd party repository.
- `compress` (Boolean) When set to true metadata files are stored in compressed format.
- `max_restore_bytes_per_sec` (String) Throttles the restore rate per node. Defaults to unlimited. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `max_snapshot_bytes_per_sec` (String) Throttles the snapshot rate per node. Defaults to 40mb. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `readonly` (Boolean) Whether the repository is read-only. The default value is `false`.

Has the attributes of exactly one of the variants below.

**Variant 1**

Read-Only:

- `account` (String) Account name.
- `container` (String) Azure container name.
- `endpoint_suffix` (String) Defines the DNS suffix for Azure Storage endpoints.
- `key` (String, Sensitive) Azure account secret key. One of key or `sas_token` should be specified.
- `sas_token` (String, Sensitive) A shared access signatures (SAS) token. One of key or `sas_token` should be specified.

**Variant 2**

Read-Only:

- `bucket` (String) Google Cloud Storage or S3 bucket name.
- `credentials` (Block List, Sensitive) Google service account credentials map (see [below for nested schema](#nestedblock--opensearch_user_config--custom_repos--settings--credentials))

**Variant 3**

Read-Only:

- `access_key` (String) AWS Access key.
- `bucket` (String) Google Cloud Storage or S3 bucket name.
- `endpoint` (String) The S3 service endpoint to connect to. If you are using an S3-compatible service then you should set this to the service’s endpoint.
- `region` (String) S3 region.
- `secret_key` (String, Sensitive) AWS secret key.
- `server_side_encryption` (Boolean) When set to true files are encrypted on server side.

<a id="nestedblock--opensearch_user_config--custom_repos--settings--credentials"></a>
### Nested Schema for `opensearch_user_config.custom_repos.settings.credentials`

Read-Only:

- `auth_provider_x509_cert_url` (String, Sensitive) The certificate service of Google. Example: `https://www.googleapis.com/oauth2/v1/certs`.
- `auth_uri` (String, Sensitive) The authentication endpoint of Google. Example: `https://accounts.google.com/o/oauth2/auth`.
- `client_email` (String, Sensitive) Email of the service account. Example: `my-service-account@some-my-project.iam.gserviceaccount.com`.
- `client_id` (String, Sensitive) Numeric client id for this service account. Example: `103654484443722885992`.
- `client_x509_cert_url` (String, Sensitive) Certificate URL for your service account. Example: `https://www.googleapis.com/robot/v1/metadata/x509/my-service-account%40some-my-project.iam.gserviceaccount.com`.
- `hmac_access_id` (String, Sensitive) The access ID for HMAC authentication with Google Cloud Storage.
- `hmac_secret` (String, Sensitive) The secret key for HMAC authentication with Google Cloud Storage.
- `private_key` (String, Sensitive) PEM-encoded private key. Example: `-----BEGIN PRIVATE KEY-----
...
-----END PRIVATE KEY-----
`.
- `private_key_id` (String, Sensitive) Hexadecimal ID number of your private key. Example: `5fdeb02a11ddf081930ac3ac60bf376a0aef8fad`.
- `project_id` (String, Sensitive) Gcloud project id. Example: `some-my-project`.
- `token_uri` (String, Sensitive) The token lease endpoint of Google. Example: `https://accounts.google.com/o/oauth2/token`.
- `type` (String, Sensitive) Always `service_account` for credentials created in Gcloud console or CLI. Example: `service_account`.
- `universe_domain` (String, Sensitive) The universe domain. The default universe domain is `googleapis.com`. Example: `{"universe_domain": "googleapis.com", ...`.




<a id="nestedblock--opensearch_user_config--gcs_migration"></a>
### Nested Schema for `opensearch_user_config.gcs_migration`

Read-Only:

- `base_path` (String) The path to the repository data within its container. The value of this setting should not start or end with a /.
- `bucket` (String) The path to the repository data within its container.
- `chunk_size` (String) Big files can be broken down into chunks during snapshotting if needed. Should be the same as for the 3rd party repository.
- `compress` (Boolean) When set to true metadata files are stored in compressed format.
- `credentials` (String, Sensitive) Google Cloud Storage credentials file content.
- `include_aliases` (Boolean) Whether to restore aliases alongside their associated indexes. Default is true.
- `indices` (String) A comma-delimited list of indices to restore from the snapshot. Multi-index syntax is supported. Example: `metrics*,logs*,data-20240823`.
- `max_restore_bytes_per_sec` (String) Throttles the restore rate per node. Defaults to unlimited. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `max_snapshot_bytes_per_sec` (String) Throttles the snapshot rate per node. Defaults to 40mb. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `readonly` (Boolean) Whether the repository is read-only. The default value is `true`.
- `restore_global_state` (Boolean) If true, restore the cluster state. Defaults to false.
- `snapshot_name` (String) The snapshot name to restore from.


<a id="nestedblock--opensearch_user_config--index_patterns"></a>
### Nested Schema for `opensearch_user_config.index_patterns`

Read-Only:

- `max_index_count` (Number) Maximum number of indexes to keep. Example: `3`.
- `pattern` (String) fnmatch pattern. Example: `logs_*_foo_*`.
- `sorting_algorithm` (String) Deletion sorting algorithm. The possible values are `alphabetical` and `creation_date`. The default value is `creation_date`.


<a id="nestedblock--opensearch_user_config--index_rollup"></a>
### Nested Schema for `opensearch_user_config.index_rollup`

Read-Only:

- `rollup_dashboards_enabled` (Boolean) Whether rollups are enabled in OpenSearch Dashboards. Defaults to true.
- `rollup_enabled` (Boolean) Whether the rollup plugin is enabled. Defaults to true.
- `rollup_search_backoff_count` (Number) How many retries the plugin should attempt for failed rollup jobs. Defaults to 5.
- `rollup_search_backoff_millis` (Number) The backoff time between retries for failed rollup jobs. Defaults to 1000ms.
- `rollup_search_search_all_jobs` (Boolean) Whether OpenSearch should return all jobs that match all specified search terms. If disabled, OpenSearch returns just one, as opposed to all, of the jobs that matches the search terms. Defaults to false.


<a id="nestedblock--opensearch_user_config--index_template"></a>
### Nested Schema for `opensearch_user_config.index_template`

Read-Only:

- `mapping_nested_objects_limit` (Number) The maximum number of nested JSON objects that a single document can contain across all nested types. This limit helps to prevent out of memory errors when a document contains too many nested objects. Default is 10000. Deprecated, use an index template instead. Example: `10000`.
- `number_of_replicas` (Number) The number of replicas each primary shard has. Deprecated, use an index template instead. Example: `1`.
- `number_of_shards` (Number) The number of primary shards that an index should have. Deprecated, use an index template instead. Example: `1`.


<a id="nestedblock--opensearch_user_config--ip_filter_object"></a>
### Nested Schema for `opensearch_user_config.ip_filter_object`

Read-Only:

- `description` (String) Description for IP filter list entry. Example: `Production service IP range`.
- `network` (String) CIDR address block. Example: `10.20.0.0/16`.


<a id="nestedblock--opensearch_user_config--jwt"></a>
### Nested Schema for `opensearch_user_config.jwt`

Read-Only:

- `enabled` (Boolean) Enables or disables JWT-based authentication for OpenSearch. When enabled, users can authenticate using JWT tokens. The default value is `false`.
- `jwt_clock_skew_tolerance_seconds` (Number) The maximum allowed time difference in seconds between the JWT issuer's clock and the OpenSearch server's clock. This helps prevent token validation failures due to minor time synchronization issues. The default value is `20`.
- `jwt_header` (String) The HTTP header name where the JWT token is transmitted. Typically `Authorization` for Bearer tokens. The default value is `Authorization`.
- `jwt_url_parameter` (String) If the JWT token is transmitted as a URL parameter instead of an HTTP header, specify the parameter name here. Example: `token`.
- `required_audience` (String) If specified, the JWT must contain an `aud` claim that matches this value. This provides additional security by ensuring the JWT was issued for the expected audience. Example: `https://myapp.example.com`.
- `required_issuer` (String) If specified, the JWT must contain an `iss` claim that matches this value. This provides additional security by ensuring the JWT was issued by the expected issuer. Example: `https://auth.example.com`.
- `roles_key` (String) The key in the JWT payload that contains the user's roles. If specified, roles will be extracted from the JWT for authorization. Example: `roles`.
- `signing_key` (String, Sensitive) The secret key used to sign and verify JWT tokens. This should be a secure, randomly generated key HMAC key or public RSA/ECDSA key. Example: `MrJiimVjKgjRKCSk0s6rcEuCz17v5ZyFRqKARfZbuZE= (HMAC) or -----BEGIN PUBLIC KEY-----
MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA...
-----END PUBLIC KEY----- (PEM)`.
- `subject_key` (String) The key in the JWT payload that contains the user's subject identifier. If not specified, the `sub` claim is used by default. Example: `sub`.


<a id="nestedblock--opensearch_user_config--openid"></a>
### Nested Schema for `opensearch_user_config.openid`

Read-Only:

- `client_id` (String) The ID of the OpenID Connect client configured in your IdP. Required.
- `client_secret` (String, Sensitive) The client secret of the OpenID Connect client configured in your IdP. Required.
- `connect_url` (String) The URL of your IdP where the Security plugin can find the OpenID Connect metadata/configuration settings. Example: `https://test-account.okta.com/app/exk491jujcVc83LEX697/sso/saml/metadata`.
- `enabled` (Boolean) Enables or disables OpenID Connect authentication for OpenSearch. When enabled, users can authenticate using OpenID Connect with an Identity Provider. The default value is `true`.
- `header` (String) HTTP header name of the JWT token. Optional. Default is Authorization. The default value is `Authorization`.
- `jwt_header` (String) The HTTP header that stores the token. Typically the Authorization header with the Bearer schema: Authorization: Bearer `<token>`. Optional. Default is Authorization. Example: `preferred_username`.
- `jwt_url_parameter` (String) If the token is not transmitted in the HTTP header, but as an URL parameter, define the name of the parameter here. Optional. Example: `preferred_username`.
- `refresh_rate_limit_count` (Number) The maximum number of unknown key IDs in the time frame. Default is 10. Optional. The default value is `10`.
- `refresh_rate_limit_time_window_ms` (Number) The time frame to use when checking the maximum number of unknown key IDs, in milliseconds. Optional.Default is 10000 (10 seconds). The default value is `10000`.
- `roles_key` (String) The key in the JSON payload that stores the user’s roles. The value of this key must be a comma-separated list of roles. Required only if you want to use roles in the JWT. Example: `roles`.
- `scope` (String) The scope of the identity token issued by the IdP. Optional. Default is openid profile email address phone.
- `subject_key` (String) The key in the JSON payload that stores the user’s name. If not defined, the subject registered claim is used. Most IdP providers use the `preferred_username` claim. Optional. Example: `preferred_username`.


<a id="nestedblock--opensearch_user_config--opensearch"></a>
### Nested Schema for `opensearch_user_config.opensearch`

Read-Only:

- `action_auto_create_index_enabled` (Boolean) Explicitly allow or block automatic creation of indices. Defaults to true.
- `action_destructive_requires_name` (Boolean) Require explicit index names when deleting.
- `auth_failure_listeners` (Block List) Opensearch Security Plugin Settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--auth_failure_listeners))
- `cluster_filecache_remote_data_ratio` (Number) Defines a limit of how much total remote data can be referenced as a ratio of the size of the disk reserved for the file cache. This is designed to be a safeguard to prevent oversubscribing a cluster. Defaults to 0.
- `cluster_max_shards_per_node` (Number) Controls the number of shards allowed in the cluster per data node. Example: `1000`.
- `cluster_remote_store` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--cluster_remote_store))
- `cluster_routing_allocation_balance_prefer_primary` (Boolean) When set to true, OpenSearch attempts to evenly distribute the primary shards between the cluster nodes. Enabling this setting does not always guarantee an equal number of primary shards on each node, especially in the event of a failover. Changing this setting to false after it was set to true does not invoke redistribution of primary shards. Default is false.
- `cluster_routing_allocation_node_concurrent_recoveries` (Number) How many concurrent incoming/outgoing shard recoveries (normally replicas) are allowed to happen on a node. Defaults to node cpu count `*` 2.
- `cluster_search_request_slowlog` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--cluster_search_request_slowlog))
- `disk_watermarks` (Block List) Watermark settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--disk_watermarks))
- `email_sender_name` (String) Sender name placeholder to be used in Opensearch Dashboards and Opensearch keystore. Example: `alert-sender`.
- `email_sender_password` (String, Sensitive) Sender password for Opensearch alerts to authenticate with SMTP server. Example: `very-secure-mail-password`.
- `email_sender_username` (String) Sender username for Opensearch alerts. Example: `jane@example.com`.
- `enable_remote_backed_storage` (Boolean) Enable remote-backed storage.
- `enable_searchable_snapshots` (Boolean) (DEPRECATED) Enable searchable snapshots.
- `enable_security_audit` (Boolean) Enable/Disable security audit.
- `enable_snapshot_api` (Boolean) Enable/Disable snapshot API for custom repositories, this requires security management to be enabled.
- `http_max_content_length` (Number) Maximum content length for HTTP requests to the OpenSearch HTTP API, in bytes. Example: `104857600`.
- `http_max_header_size` (Number) The max size of allowed headers, in bytes. Example: `8192`.
- `http_max_initial_line_length` (Number) The max length of an HTTP URL, in bytes. Example: `4096`.
- `indices_fielddata_cache_size` (Number) Relative amount. Maximum amount of heap memory used for field data cache. This is an expert setting; decreasing the value too much will increase overhead of loading field data; too much memory used for field data cache will decrease amount of heap available for other operations.
- `indices_memory_index_buffer_size` (Number) Percentage value. Default is 10%. Total amount of heap used for indexing buffer, before writing segments to disk. This is an expert setting. Too low value will slow down indexing; too high value will increase indexing performance but causes performance issues for query performance.
- `indices_memory_max_index_buffer_size` (Number) Absolute value. Default is unbound. Doesn't work without `indices.memory.index_buffer_size`. Maximum amount of heap used for query cache, an absolute `indices.memory.index_buffer_size` maximum hard limit.
- `indices_memory_min_index_buffer_size` (Number) Absolute value. Default is 48mb. Doesn't work without `indices.memory.index_buffer_size`. Minimum amount of heap used for query cache, an absolute `indices.memory.index_buffer_size` minimal hard limit.
- `indices_queries_cache_size` (Number) Percentage value. Default is 10%. Maximum amount of heap used for query cache. This is an expert setting. Too low value will decrease query performance and increase performance for other operations; too high value will cause issues with other OpenSearch functionality.
- `indices_query_bool_max_clause_count` (Number) Maximum number of clauses Lucene BooleanQuery can have. The default value (1024) is relatively high, and increasing it may cause performance issues. Investigate other approaches first before increasing this value.
- `indices_recovery_max_bytes_per_sec` (Number) Limits total inbound and outbound recovery traffic for each node. Applies to both peer recoveries as well as snapshot recoveries (i.e., restores from a snapshot). Defaults to 40mb.
- `indices_recovery_max_concurrent_file_chunks` (Number) Number of file chunks sent in parallel for each recovery. Defaults to 2.
- `ism_enabled` (Boolean) Specifies whether ISM is enabled or not.
- `ism_history_enabled` (Boolean) Specifies whether audit history is enabled or not. The logs from ISM are automatically indexed to a logs document.
- `ism_history_max_age` (Number) The maximum age before rolling over the audit history index in hours. Example: `24`.
- `ism_history_max_docs` (Number) The maximum number of documents before rolling over the audit history index. Example: `2500000`.
- `ism_history_rollover_check_period` (Number) The time between rollover checks for the audit history index in hours. Example: `8`.
- `ism_history_rollover_retention_period` (Number) How long audit history indices are kept in days. Example: `30`.
- `knn_cache_item_expiry_enabled` (Boolean) Enable or disable removing KNN graphs from the cache when they are idle. Disabled by default.
- `knn_cache_item_expiry_minutes` (Number) If enabled, the amount of time in minutes a KNN graph can be idle in the cache before being evicted. Example: `180`.
- `knn_circuit_breaker_unset_percentage` (Number) The native memory usage, as a percentage below the KNN memory circuit breaker limit, at which a tripped circuit breaker resets. Defaults to 5%.
- `knn_memory_circuit_breaker_enabled` (Boolean) Enable or disable KNN memory circuit breaker. Defaults to true.
- `knn_memory_circuit_breaker_limit` (Number) Maximum amount of memory in percentage that can be used for the KNN index. Defaults to 50% of the JVM heap size. 0 is used to set it to null which can be used to invalidate caches.
- `ml_commons_connector_access_control_enabled` (Boolean) When set to true, the setting allows admins to control access and permissions to the connector API using `backend_roles`. Defaults to false.
- `ml_commons_max_model_on_node` (Number) Maximum number of ML models that can be deployed on a single ML node. Defaults to 10.
- `ml_commons_model_access_control_enabled` (Boolean) Enable or disable model access control for ML Commons. When enabled, access to ML models is controlled by security permissions. Defaults to false.
- `ml_commons_model_auto_deploy_enable` (Boolean) For externally hosted models only: automatically deploy a model on its first predict request instead of requiring an explicit deploy call first. Defaults to true.
- `ml_commons_model_auto_redeploy_enable` (Boolean) Automatically redeploy deployed or partially deployed models after ML nodes rejoin the cluster, e.g. after a node replacement. Defaults to true.
- `ml_commons_native_memory_threshold` (Number) Native memory threshold percentage for ML Commons. Controls the maximum percentage of native memory that can be used by ML Commons operations. Defaults to 90%.
- `ml_commons_only_run_on_ml_node` (Boolean) Enable or disable running ML Commons tasks only on ML nodes. When enabled, ML tasks will only execute on nodes designated as ML nodes. Defaults to true.
- `ml_commons_trusted_connector_endpoints_regex` (List of String) Adds the trusted endpoints to the cluster settings. Supports Java regex expressions.
- `node_search_cache_size` (String) Defines a limit of how much total remote data can be referenced as a ratio of the size of the disk reserved for the file cache. This is designed to be a safeguard to prevent oversubscribing a cluster. Defaults to 5gb. Requires restarting all OpenSearch nodes.
- `override_main_response_version` (Boolean) Compatibility mode sets OpenSearch to report its version as `7.10` so clients continue to work. Default is false. Deprecated and ignored for service version `3.3` and higher.
- `plugins_alerting_filter_by_backend_roles` (Boolean) Enable or disable filtering of alerting by backend roles. Requires Security plugin. Defaults to false.
- `reindex_remote_whitelist` (List of String) Whitelisted addresses for reindexing. Changing this value will cause all OpenSearch instances to restart.
- `remote_store` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--remote_store))
- `script_max_compilations_rate` (String) Script compilation circuit breaker limits the number of inline script compilations within a period of time. Default is use-context. Example: `75/5m`.
- `search_backpressure` (Block List) Search Backpressure Settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_backpressure))
- `search_cancel_after_time_interval` (String) Hard limit for search requests. When it is reached, the search task is cancelled and the request fails. OpenSearch default value is used when this is not defined. Example: `5m`.
- `search_default_search_timeout` (String) Soft timeout for search requests that don't set their own timeout. When it is reached, the search returns partial results with `timed_out: true`, and the search task keeps running unless it is cancelled. OpenSearch default value is used when this is not defined. Example: `30s`.
- `search_insights_top_queries` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_insights_top_queries))
- `search_max_buckets` (Number) Maximum number of aggregation buckets allowed in a single response. OpenSearch default value is used when this is not defined. Example: `10000`.
- `segrep` (Block List) Segment Replication Backpressure Settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--segrep))
- `shard_indexing_pressure` (Block List) Shard indexing back pressure settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure))
- `thread_pool_analyze_queue_size` (Number) Size for the thread pool queue. See documentation for exact details.
- `thread_pool_analyze_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.
- `thread_pool_force_merge_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.
- `thread_pool_get_queue_size` (Number) Size for the thread pool queue. See documentation for exact details.
- `thread_pool_get_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.
- `thread_pool_search_queue_size` (Number) Size for the thread pool queue. See documentation for exact details.
- `thread_pool_search_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.
- `thread_pool_search_throttled_queue_size` (Number) Size for the thread pool queue. See documentation for exact details.
- `thread_pool_search_throttled_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.
- `thread_pool_write_queue_size` (Number) Size for the thread pool queue. See documentation for exact details.
- `thread_pool_write_size` (Number) Size for the thread pool. See documentation for exact details. Do note this may have maximum value depending on CPU count - value is automatically lowered if set to higher than maximum value.

<a id="nestedblock--opensearch_user_config--opensearch--auth_failure_listeners"></a>
### Nested Schema for `opensearch_user_config.opensearch.auth_failure_listeners`

Read-Only:

- `internal_authentication_backend_limiting` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--auth_failure_listeners--internal_authentication_backend_limiting))

<a id="nestedblock--opensearch_user_config--opensearch--auth_failure_listeners--internal_authentication_backend_limiting"></a>
### Nested Schema for `opensearch_user_config.opensearch.auth_failure_listeners.internal_authentication_backend_limiting`

Read-Only:

- `allowed_tries` (Number) The number of login attempts allowed before login is blocked. Example: `10`.
- `authentication_backend` (String) `internal_authentication_backend_limiting.authentication_backend`. The possible value is `internal`.
- `block_expiry_seconds` (Number) The duration of time that login remains blocked after a failed login. Example: `600`.
- `max_blocked_clients` (Number) `internal_authentication_backend_limiting.max_blocked_clients`. Example: `100000`.
- `max_tracked_clients` (Number) The maximum number of tracked IP addresses that have failed login. Example: `100000`.
- `time_window_seconds` (Number) The window of time in which the value for `allowed_tries` is enforced. Example: `3600`.
- `type` (String) `internal_authentication_backend_limiting.type`. The possible value is `username`.



<a id="nestedblock--opensearch_user_config--opensearch--cluster_remote_store"></a>
### Nested Schema for `opensearch_user_config.opensearch.cluster_remote_store`

Read-Only:

- `state_global_metadata_upload_timeout` (String) The amount of time to wait for the cluster state upload to complete. Defaults to 20s.
- `state_metadata_manifest_upload_timeout` (String) The amount of time to wait for the manifest file upload to complete. The manifest file contains the details of each of the files uploaded for a single cluster state, both index metadata files and global metadata files. Defaults to 20s.
- `translog_buffer_interval` (String) The default value of the translog buffer interval used when performing periodic translog updates. This setting is only effective when the index setting `index.remote_store.translog.buffer_interval` is not present. Defaults to 650ms.
- `translog_max_readers` (Number) Sets the maximum number of open translog files for remote-backed indexes. This limits the total number of translog files per shard. After reaching this limit, the remote store flushes the translog files. Default is 1000. The minimum required is 100. Example: `1000`.


<a id="nestedblock--opensearch_user_config--opensearch--cluster_search_request_slowlog"></a>
### Nested Schema for `opensearch_user_config.opensearch.cluster_search_request_slowlog`

Read-Only:

- `level` (String) Log level. The possible values are `debug`, `info`, `trace` and `warn`. The default value is `trace`.
- `threshold` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--cluster_search_request_slowlog--threshold))

<a id="nestedblock--opensearch_user_config--opensearch--cluster_search_request_slowlog--threshold"></a>
### Nested Schema for `opensearch_user_config.opensearch.cluster_search_request_slowlog.threshold`

Read-Only:

- `debug` (String) Debug threshold for total request took time. The value should be in the form count and unit, where unit one of (s,m,h,d,nanos,ms,micros) or `-1`. Default is `-1`.
- `info` (String) Info threshold for total request took time. The value should be in the form count and unit, where unit one of (s,m,h,d,nanos,ms,micros) or `-1`. Default is `-1`.
- `trace` (String) Trace threshold for total request took time. The value should be in the form count and unit, where unit one of (s,m,h,d,nanos,ms,micros) or `-1`. Default is `-1`.
- `warn` (String) Warning threshold for total request took time. The value should be in the form count and unit, where unit one of (s,m,h,d,nanos,ms,micros) or `-1`. Default is `-1`.



<a id="nestedblock--opensearch_user_config--opensearch--disk_watermarks"></a>
### Nested Schema for `opensearch_user_config.opensearch.disk_watermarks`

Read-Only:

- `flood_stage` (Number) The flood stage watermark for disk usage. Example: `95`.
- `high` (Number) The high watermark for disk usage. Example: `90`.
- `low` (Number) The low watermark for disk usage. Example: `85`.


<a id="nestedblock--opensearch_user_config--opensearch--remote_store"></a>
### Nested Schema for `opensearch_user_config.opensearch.remote_store`

Read-Only:

- `segment_pressure_bytes_lag_variance_factor` (Number) The variance factor that is used together with the moving average to calculate the dynamic bytes lag threshold for activating remote segment backpressure. Defaults to 10.
- `segment_pressure_consecutive_failures_limit` (Number) The minimum consecutive failure count for activating remote segment backpressure. Defaults to 5.
- `segment_pressure_enabled` (Boolean) Enables remote segment backpressure. Default is `true`.
- `segment_pressure_time_lag_variance_factor` (Number) The variance factor that is used together with the moving average to calculate the dynamic time lag threshold for activating remote segment backpressure. Defaults to 10.


<a id="nestedblock--opensearch_user_config--opensearch--search_backpressure"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_backpressure`

Read-Only:

- `mode` (String) The search backpressure mode. Valid values are `monitor_only`, enforced, or disabled. Default is `monitor_only`. The possible values are `disabled`, `enforced` and `monitor_only`.
- `node_duress` (Block List) Node duress settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_backpressure--node_duress))
- `search_shard_task` (Block List) Search shard settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_backpressure--search_shard_task))
- `search_task` (Block List) Search task settings (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_backpressure--search_task))

<a id="nestedblock--opensearch_user_config--opensearch--search_backpressure--node_duress"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_backpressure.node_duress`

Read-Only:

- `cpu_threshold` (Number) The CPU usage threshold (as a percentage) required for a node to be considered to be under duress. Default is `0.9`.
- `heap_threshold` (Number) The heap usage threshold (as a percentage) required for a node to be considered to be under duress. Default is `0.7`.
- `num_successive_breaches` (Number) The number of successive limit breaches after which the node is considered to be under duress. Default is 3.


<a id="nestedblock--opensearch_user_config--opensearch--search_backpressure--search_shard_task"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_backpressure.search_shard_task`

Read-Only:

- `cancellation_burst` (Number) The maximum number of search tasks to cancel in a single iteration of the observer thread. Default is `10.0`.
- `cancellation_rate` (Number) The maximum number of tasks to cancel per millisecond of elapsed time. Default is `0.003`.
- `cancellation_ratio` (Number) The maximum number of tasks to cancel, as a percentage of successful task completions. Default is `0.1`.
- `cpu_time_millis_threshold` (Number) The CPU usage threshold (in milliseconds) required for a single search shard task before it is considered for cancellation. Default is 15000.
- `elapsed_time_millis_threshold` (Number) The elapsed time threshold (in milliseconds) required for a single search shard task before it is considered for cancellation. Default is 30000.
- `heap_moving_average_window_size` (Number) The number of previously completed search shard tasks to consider when calculating the rolling average of heap usage. Default is 100.
- `heap_percent_threshold` (Number) The heap usage threshold (as a percentage) required for a single search shard task before it is considered for cancellation. Default is `0.5`.
- `heap_variance` (Number) The minimum variance required for a single search shard task’s heap usage compared to the rolling average of previously completed tasks before it is considered for cancellation. Default is `2.0`.
- `total_heap_percent_threshold` (Number) The heap usage threshold (as a percentage) required for the sum of heap usages of all search shard tasks before cancellation is applied. Default is `0.5`.


<a id="nestedblock--opensearch_user_config--opensearch--search_backpressure--search_task"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_backpressure.search_task`

Read-Only:

- `cancellation_burst` (Number) The maximum number of search tasks to cancel in a single iteration of the observer thread. Default is `5.0`.
- `cancellation_rate` (Number) The maximum number of search tasks to cancel per millisecond of elapsed time. Default is `0.003`.
- `cancellation_ratio` (Number) The maximum number of search tasks to cancel, as a percentage of successful search task completions. Default is `0.1`.
- `cpu_time_millis_threshold` (Number) The CPU usage threshold (in milliseconds) required for an individual parent task before it is considered for cancellation. Default is 30000.
- `elapsed_time_millis_threshold` (Number) The elapsed time threshold (in milliseconds) required for an individual parent task before it is considered for cancellation. Default is 45000.
- `heap_moving_average_window_size` (Number) The window size used to calculate the rolling average of the heap usage for the completed parent tasks. Default is 10.
- `heap_percent_threshold` (Number) The heap usage threshold (as a percentage) required for an individual parent task before it is considered for cancellation. Default is `0.2`.
- `heap_variance` (Number) The heap usage variance required for an individual parent task before it is considered for cancellation. A task is considered for cancellation when taskHeapUsage is greater than or equal to heapUsageMovingAverage `*` variance. Default is `2.0`.
- `total_heap_percent_threshold` (Number) The heap usage threshold (as a percentage) required for the sum of heap usages of all search tasks before cancellation is applied. Default is `0.5`.



<a id="nestedblock--opensearch_user_config--opensearch--search_insights_top_queries"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_insights_top_queries`

Read-Only:

- `cpu` (Block List) Top N queries monitoring by CPU (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--cpu))
- `latency` (Block List) Top N queries monitoring by latency (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--latency))
- `memory` (Block List) Top N queries monitoring by memory (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--memory))

<a id="nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--cpu"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_insights_top_queries.cpu`

Read-Only:

- `enabled` (Boolean) Enable or disable top N query monitoring by the metric. The default value is `false`.
- `top_n_size` (Number) Specify the value of N for the top N queries by the metric.
- `window_size` (String) Configure the window size of the top N queries. The value should be a time value with unit, e.g. 1m, 5s, 1h.


<a id="nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--latency"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_insights_top_queries.latency`

Read-Only:

- `enabled` (Boolean) Enable or disable top N query monitoring by the metric. The default value is `false`.
- `top_n_size` (Number) Specify the value of N for the top N queries by the metric.
- `window_size` (String) Configure the window size of the top N queries. The value should be a time value with unit, e.g. 1m, 5s, 1h.


<a id="nestedblock--opensearch_user_config--opensearch--search_insights_top_queries--memory"></a>
### Nested Schema for `opensearch_user_config.opensearch.search_insights_top_queries.memory`

Read-Only:

- `enabled` (Boolean) Enable or disable top N query monitoring by the metric. The default value is `false`.
- `top_n_size` (Number) Specify the value of N for the top N queries by the metric.
- `window_size` (String) Configure the window size of the top N queries. The value should be a time value with unit, e.g. 1m, 5s, 1h.



<a id="nestedblock--opensearch_user_config--opensearch--segrep"></a>
### Nested Schema for `opensearch_user_config.opensearch.segrep`

Read-Only:

- `pressure_checkpoint_limit` (Number) The maximum number of indexing checkpoints that a replica shard can fall behind when copying from primary. Once `segrep.pressure.checkpoint.limit` is breached along with `segrep.pressure.time.limit`, the segment replication backpressure mechanism is initiated. Default is 4 checkpoints. The default value is `4`.
- `pressure_enabled` (Boolean) Enables the segment replication backpressure mechanism. Default is false. The default value is `false`.
- `pressure_replica_stale_limit` (Number) The maximum number of stale replica shards that can exist in a replication group. Once `segrep.pressure.replica.stale.limit` is breached, the segment replication backpressure mechanism is initiated. Default is .5, which is 50% of a replication group. The default value is `0.5`.
- `pressure_time_limit` (String) The maximum amount of time that a replica shard can take to copy from the primary shard. Once `segrep.pressure.time.limit` is breached along with `segrep.pressure.checkpoint.limit`, the segment replication backpressure mechanism is initiated. Default is 5 minutes. The default value is `5m`.


<a id="nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure"></a>
### Nested Schema for `opensearch_user_config.opensearch.shard_indexing_pressure`

Read-Only:

- `enabled` (Boolean) Enable or disable shard indexing backpressure. Default is false.
- `enforced` (Boolean) Run shard indexing backpressure in shadow mode or enforced mode. In shadow mode (value set as false), shard indexing backpressure tracks all granular-level metrics, but it doesn’t actually reject any indexing requests. In enforced mode (value set as true), shard indexing backpressure rejects any requests to the cluster that might cause a dip in its performance. Default is false.
- `operating_factor` (Block List) Operating factor (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--operating_factor))
- `primary_parameter` (Block List) Primary parameter (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter))

<a id="nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--operating_factor"></a>
### Nested Schema for `opensearch_user_config.opensearch.shard_indexing_pressure.operating_factor`

Read-Only:

- `lower` (Number) Specify the lower occupancy limit of the allocated quota of memory for the shard. If the total memory usage of a shard is below this limit, shard indexing backpressure decreases the current allocated memory for that shard. Default is `0.75`.
- `optimal` (Number) Specify the optimal occupancy of the allocated quota of memory for the shard. If the total memory usage of a shard is at this level, shard indexing backpressure doesn’t change the current allocated memory for that shard. Default is `0.85`.
- `upper` (Number) Specify the upper occupancy limit of the allocated quota of memory for the shard. If the total memory usage of a shard is above this limit, shard indexing backpressure increases the current allocated memory for that shard. Default is `0.95`.


<a id="nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter"></a>
### Nested Schema for `opensearch_user_config.opensearch.shard_indexing_pressure.primary_parameter`

Read-Only:

- `node` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter--node))
- `shard` (Block List) (see [below for nested schema](#nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter--shard))

<a id="nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter--node"></a>
### Nested Schema for `opensearch_user_config.opensearch.shard_indexing_pressure.primary_parameter.node`

Read-Only:

- `soft_limit` (Number) Define the percentage of the node-level memory threshold that acts as a soft indicator for strain on a node. Default is `0.7`.


<a id="nestedblock--opensearch_user_config--opensearch--shard_indexing_pressure--primary_parameter--shard"></a>
### Nested Schema for `opensearch_user_config.opensearch.shard_indexing_pressure.primary_parameter.shard`

Read-Only:

- `min_limit` (Number) Specify the minimum assigned quota for a new shard in any role (coordinator, primary, or replica). Shard indexing backpressure increases or decreases this allocated quota based on the inflow of traffic for the shard. Default is `0.001`.





<a id="nestedblock--opensearch_user_config--opensearch_dashboards"></a>
### Nested Schema for `opensearch_user_config.opensearch_dashboards`

Read-Only:

- `enabled` (Boolean) Enable or disable OpenSearch Dashboards. The default value is `true`.
- `max_old_space_size` (Number) Limits the maximum amount of memory (in MiB) the OpenSearch Dashboards process can use. This sets the `max_old_space_size` option of the nodejs running the OpenSearch Dashboards. Note: the memory reserved by OpenSearch Dashboards is not available for OpenSearch. The default value is `128`.
- `multiple_data_source_enabled` (Boolean) Enable or disable multiple data sources in OpenSearch Dashboards. The default value is `true`.
- `opensearch_request_timeout` (Number) Timeout in milliseconds for requests made by OpenSearch Dashboards towards OpenSearch. The default value is `30000`.
- `session_keepalive` (Boolean) Determines whether the session TTL resets (is “kept alive”) on each user activity. Optional. Default is true. The default value is `true`.
- `session_ttl` (String) Defines the time-to-live (TTL) for user sessions. The value should be a time value with unit, e.g. 1m, 5s, 1h, 3d, 100ms. Default is 1 hour. The default value is `1h`.


<a id="nestedblock--opensearch_user_config--private_access"></a>
### Nested Schema for `opensearch_user_config.private_access`

Read-Only:

- `opensearch` (Boolean) Allow clients to connect to opensearch with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `opensearch_dashboards` (Boolean) Allow clients to connect to `opensearch_dashboards` with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.
- `prometheus` (Boolean) Allow clients to connect to prometheus with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.


<a id="nestedblock--opensearch_user_config--privatelink_access"></a>
### Nested Schema for `opensearch_user_config.privatelink_access`

Read-Only:

- `opensearch` (Boolean) Enable opensearch.
- `opensearch_dashboards` (Boolean) Enable `opensearch_dashboards`.
- `prometheus` (Boolean) Enable prometheus.


<a id="nestedblock--opensearch_user_config--public_access"></a>
### Nested Schema for `opensearch_user_config.public_access`

Read-Only:

- `opensearch` (Boolean) Allow clients to connect to opensearch from the public internet for service nodes that are in a project VPC or another type of private network.
- `opensearch_dashboards` (Boolean) Allow clients to connect to `opensearch_dashboards` from the public internet for service nodes that are in a project VPC or another type of private network.
- `prometheus` (Boolean) Allow clients to connect to prometheus from the public internet for service nodes that are in a project VPC or another type of private network.


<a id="nestedblock--opensearch_user_config--s3_migration"></a>
### Nested Schema for `opensearch_user_config.s3_migration`

Read-Only:

- `access_key` (String) AWS Access key.
- `base_path` (String) The path to the repository data within its container. The value of this setting should not start or end with a /.
- `bucket` (String) S3 bucket name.
- `chunk_size` (String) Big files can be broken down into chunks during snapshotting if needed. Should be the same as for the 3rd party repository.
- `compress` (Boolean) When set to true metadata files are stored in compressed format.
- `endpoint` (String) The S3 service endpoint to connect to. If you are using an S3-compatible service then you should set this to the service’s endpoint.
- `include_aliases` (Boolean) Whether to restore aliases alongside their associated indexes. Default is true.
- `indices` (String) A comma-delimited list of indices to restore from the snapshot. Multi-index syntax is supported. Example: `metrics*,logs*,data-20240823`.
- `max_restore_bytes_per_sec` (String) Throttles the restore rate per node. Defaults to unlimited. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `max_snapshot_bytes_per_sec` (String) Throttles the snapshot rate per node. Defaults to 40mb. Note that if the recovery settings for managed services are set, this value is overridden by the recovery settings. Value should be a byte size with unit, e.g. 40mb, 100kb, 1gb.
- `readonly` (Boolean) Whether the repository is read-only. The default value is `true`.
- `region` (String) S3 region.
- `restore_global_state` (Boolean) If true, restore the cluster state. Defaults to false.
- `secret_key` (String, Sensitive) AWS secret key.
- `server_side_encryption` (Boolean) When set to true files are encrypted on server side.
- `snapshot_name` (String) The snapshot name to restore from.


<a id="nestedblock--opensearch_user_config--saml"></a>
### Nested Schema for `opensearch_user_config.saml`

Read-Only:

- `enabled` (Boolean) Enables or disables SAML-based authentication for OpenSearch. When enabled, users can authenticate using SAML with an Identity Provider. The default value is `true`.
- `idp_entity_id` (String) The unique identifier for the Identity Provider (IdP) entity that is used for SAML authentication. This value is typically provided by the IdP. Example: `test-idp-entity-id`.
- `idp_metadata_url` (String) The URL of the SAML metadata for the Identity Provider (IdP). This is used to configure SAML-based authentication with the IdP. Example: `https://test-account.okta.com/app/exk491jujcVc83LEX697/sso/saml/metadata`.
- `idp_pemtrustedcas_content` (String) This parameter specifies the PEM-encoded root certificate authority (CA) content for the SAML identity provider (IdP) server verification. The root CA content is used to verify the SSL/TLS certificate presented by the server. Example: `-----BEGIN CERTIFICATE-----
...
-----END CERTIFICATE-----
`.
- `roles_key` (String) Optional. Specifies the attribute in the SAML response where role information is stored, if available. Role attributes are not required for SAML authentication, but can be included in SAML assertions by most Identity Providers (IdPs) to determine user access levels or permissions. Example: `RoleName`.
- `sp_entity_id` (String) The unique identifier for the Service Provider (SP) entity that is used for SAML authentication. This value is typically provided by the SP. Example: `test-sp-entity-id`.
- `subject_key` (String) Optional. Specifies the attribute in the SAML response where the subject identifier is stored. If not configured, the NameID attribute is used by default. Example: `NameID`.



<a id="nestedblock--service_integrations"></a>
### Nested Schema for `service_integrations`

Read-Only:

- `integration_type` (String) Type of the service integration.
- `source_service_name` (String) Name of the source service.


<a id="nestedblock--tag"></a>
### Nested Schema for `tag`

Read-Only:

- `key` (String) Service tag key.
- `value` (String) Service tag value.


<a id="nestedblock--tech_emails"></a>
### Nested Schema for `tech_emails`

Read-Only:

- `email` (String) An email address to contact for technical issues.
