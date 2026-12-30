---
page_title: "aiven_grafana Resource - terraform-provider-aiven"
subcategory: ""
description: |-
  Creates and manages an Aiven for Grafana® https://aiven.io/docs/products/grafana service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.
---

# aiven_grafana (Resource)

Creates and manages an [Aiven for Grafana®](https://aiven.io/docs/products/grafana) service. If a refresh can't find this resource, it's removed from the state and a new create plan is generated.

## Example Usage

```terraform
resource "aiven_grafana" "example" {
  project      = "my-project" // Force new
  service_name = "my-grafana" // Force new
  plan         = "startup-1"

  // OPTIONAL FIELDS
  additional_disk_space   = "1GiB"
  cloud_name              = "google-europe-west1"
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
    deployment_state            = "deployed"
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
  grafana = [{
    uris = ["foo"]
  }]
  maintenance_window_enabled = true
  service_host               = "foo"
  service_password           = "password123"
  service_port               = 42
  service_type               = "grafana"
  service_uri                = "foo"
  service_username           = "foo"
  state                      = "POWEROFF"
  */
}
```

## Schema

### Required

- `plan` (String) Plans define the computing resources allocated for the service. The plan names lowercase alphanumeric values in the format `TIER-MEMORY`, for example: `business-8` or `startup-32`. The available options can be seen on the [Aiven pricing page](https://aiven.io/pricing). Kafka Classic plan names are shown in the [Aiven Console](https://console.aiven.io). When changing to a smaller plan, the new plan must have enough disk space to store all current data. Switching to a plan with fewer nodes is not supported for all services. Length must be between `1` and `128`. Must match pattern: `^[a-z][a-z0-9_-]*[a-z0-9]$`.
- `project` (String) The name of the project this resource belongs to. Maximum length: `63`. Must match pattern: `^[a-zA-Z0-9_-]*$`. Changing this property forces recreation of the resource.
- `service_name` (String) Specifies the actual name of the service. The name cannot be changed later without destroying and re-creating the service so name should be picked based on intended service usage rather than current attributes. Length must be between `1` and `64`. Changing this property forces recreation of the resource.

### Optional

- `additional_disk_space` (String) Add [disk storage](https://aiven.io/docs/platform/howto/add-storage-space) to the default disk space defined by the `plan`. The increment size depends on the service type, cloud provider and plan; see the `disk_space_step` attribute for the value that applies to your service. The maximum value also depends on the service type and cloud provider. Removing additional storage causes the service nodes to go through a rolling restart, and there might be a short downtime for services without an autoscaler integration or high availability capabilities. The field can be safely removed when autoscaler is enabled without causing any changes. The field conflicts with `disk_space`. Must match pattern: `^[1-9][0-9]*(GiB|G)$`.
- `cloud_name` (String) The cloud provider and region the service is hosted in. The format is `provider-region`, for example: `google-europe-west1`. The [available cloud regions](https://aiven.io/docs/platform/reference/list_of_clouds) can differ per project and service. Changing this value [migrates the service to another cloud provider or region](https://aiven.io/docs/platform/howto/migrate-services-cloud-region). The migration runs in the background and includes a DNS update to redirect traffic to the new region. Most services experience no downtime, but some databases may have a brief interruption during DNS propagation. Length must be between `1` and `256`.
- `cmk_id` (String) UUID of the Customer Managed Key (CMK) used to apply [bring your own key (BYOK) encryption](https://aiven.io/docs/platform/howto/bring-your-own-key) to this service's data at rest. You can register a CMK for an Aiven project using the `aiven_cmk` resource. Removing this attribute doesn't remove the CMK association. To remove it from this service, set this attribute to the all-zero UUID `00000000-0000-0000-0000-000000000000`. Length must be exactly `36`.
- `disk_space` (String) Service disk space to set. Possible values depend on the service type, the cloud provider and the project. Reducing will result in the service rebalancing. The field conflicts with `additional_disk_space`. Must match pattern: `^[1-9][0-9]*(GiB|G)$`.
- `grafana_user_config` (Block List, Max: 1) Grafana user configurable settings. **Warning:** There's no way to reset advanced configuration options to default. Options that you add cannot be removed later (see [below for nested schema](#nestedblock--grafana_user_config))
- `maintenance_window_dow` (String) Day of week when maintenance operations should be performed. One monday, tuesday, wednesday, etc. The possible values are `monday`, `tuesday`, `wednesday`, `thursday`, `friday`, `saturday` and `sunday`.
- `maintenance_window_time` (String) Time of day when maintenance operations should be performed. UTC time in HH:mm:ss format. Must match pattern: `^(2[0-3]|[01][0-9]):[0-5][0-9]:[0-5][0-9]$`.
- `project_vpc_id` (String) Specifies the VPC the service should run in. If the value is not set, the service runs on the Public Internet. The VPC must be in the same cloud and region as the service itself. The service can be freely moved to and from VPC after creation, but doing so triggers migration to new servers, so the operation can take a significant amount of time to complete if the service has a lot of data. When set, give the value as a reference to set up dependencies correctly.
- `service_integrations` (Block Set) Service integrations to specify when creating a service. Not applied after initial service creation (see [below for nested schema](#nestedblock--service_integrations))
- `static_ips` (Set of String) Static IPs that are going to be associated with this service. Once a static ip resource is in the `assigned` state it cannot be unbound from the node again. Please assign a value using the `toset` function. The default value is `[]`.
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
- `grafana` (Attributes List, Max: 1, Sensitive) Values provided by the Grafana server (see [below for nested schema](#nestedatt--grafana))
- `id` (String) Resource ID composed as: `project/service_name`.
- `maintenance_window_enabled` (Boolean) Indicates whether the maintenance window is currently enabled for this service.
- `service_host` (String) The hostname of the service.
- `service_password` (String, Sensitive) Password used for connecting to the service, if applicable.
- `service_port` (Number) The port of the service.
- `service_type` (String) Aiven internal service type code.
- `service_uri` (String, Sensitive) URI for connecting to the service. Service specific info is under "kafka", "pg", etc.
- `service_username` (String) Username used for connecting to the service, if applicable.
- `state` (String) Service state. To power a service on or off, [use the Aiven Console or Aiven CLI](https://aiven.io/docs/platform/concepts/service-power-cycle). Services cannot be powered on or off with Terraform. The possible values are `POWEROFF`, `REBALANCING`, `REBUILDING` and `RUNNING`.

<a id="nestedblock--grafana_user_config"></a>
### Nested Schema for `grafana_user_config`

Optional:

- `additional_backup_regions` (List of String) Additional Cloud Regions for Backup Replication.
- `alerting_enabled` (Boolean, Deprecated) Alerting enabled. **Deprecated**: Setting has no effect with Grafana 11 and onward. Enable or disable Grafana legacy alerting functionality. This should not be enabled with `unified_alerting_enabled`.
- `alerting_error_or_timeout` (String) Default error or timeout setting for new alerting rules. The possible values are `alerting` and `keep_state`.
- `alerting_max_annotations_to_keep` (Number) Max number of alert annotations that Grafana stores. 0 (default) keeps all alert annotations. Maximum value: `1000000`. Example: `0`.
- `alerting_nodata_or_nullvalues` (String) Default value for 'no data or null values' for new alerting rules. The possible values are `alerting`, `keep_state`, `no_data` and `ok`.
- `allow_embedding` (Boolean) Allow embedding Grafana dashboards with iframe/frame/object/embed tags. Disabled by default to limit impact of clickjacking.
- `auth_azuread` (Block List, Max: 1) Azure AD OAuth integration (see [below for nested schema](#nestedblock--grafana_user_config--auth_azuread))
- `auth_basic_enabled` (Boolean) Enable or disable basic authentication form, used by Grafana built-in login.
- `auth_generic_oauth` (Block List, Max: 1) Generic OAuth integration (see [below for nested schema](#nestedblock--grafana_user_config--auth_generic_oauth))
- `auth_github` (Block List, Max: 1) Github Auth integration (see [below for nested schema](#nestedblock--grafana_user_config--auth_github))
- `auth_gitlab` (Block List, Max: 1) GitLab Auth integration (see [below for nested schema](#nestedblock--grafana_user_config--auth_gitlab))
- `auth_google` (Block List, Max: 1) Google Auth integration (see [below for nested schema](#nestedblock--grafana_user_config--auth_google))
- `cookie_samesite` (String) Cookie SameSite attribute: `strict` prevents sending cookie for cross-site requests, effectively disabling direct linking from other sites to Grafana. `lax` is the default value. The possible values are `lax`, `none` and `strict`.
- `custom_domain` (String) Serve the web frontend using a custom CNAME pointing to the Aiven DNS name. When you set a custom domain for a service deployed in a VPC, the service certificate is only created for the `public-*` hostname and the custom domain. Maximum length: `255`. Example: `grafana.example.org`.
- `dashboard_previews_enabled` (Boolean, Deprecated) Enable dashboard previews. **Deprecated**: Setting has no effect. Dashboard previews were removed from Grafana upstream, and Aiven for Grafana no longer ships the image renderer plugin that this setting used to enable.
- `dashboard_scenes_enabled` (Boolean, Deprecated) Enable scenes renderer for dashboards. **Deprecated**: Setting has no effect with Grafana 11 and onward. Grafana renders dashboards with the Scenes Library by default.
- `dashboards_min_refresh_interval` (String) Signed sequence of decimal numbers, followed by a unit suffix (ms, s, m, h, d), e.g. 30s, 1h. Maximum length: `16`. Must match pattern: `^[0-9]+(ms|s|m|h|d)$`. Example: `5s`.
- `dashboards_versions_to_keep` (Number) Dashboard versions to keep per dashboard. Value must be between `1` and `100`. Example: `20`.
- `dataproxy_send_user_header` (Boolean) Send `X-Grafana-User` header to data source.
- `dataproxy_timeout` (Number) Timeout for data proxy requests in seconds. Value must be between `15` and `90`. Example: `30`.
- `date_formats` (Block List, Max: 1) Grafana date format specifications (see [below for nested schema](#nestedblock--grafana_user_config--date_formats))
- `disable_gravatar` (Boolean) Set to true to disable gravatar. Defaults to false (gravatar is enabled).
- `editors_can_admin` (Boolean) Editors can manage folders, teams and dashboards created by them.
- `external_image_storage` (Block List, Max: 1) External image store settings (see [below for nested schema](#nestedblock--grafana_user_config--external_image_storage))
- `google_analytics_ua_id` (String) Google Analytics ID. Maximum length: `64`. Must match pattern: `^(G|UA|YT|MO)-[a-zA-Z0-9-]+$`. Example: `UA-123456-4`.
- `grafana_version` (String) Grafana major version. The possible values are `11`, `12` and `13`.
- `ip_filter` (Set of String, Deprecated) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter_object` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]`. **Deprecated**: Deprecated. Use `ip_filter_string` instead.
- `ip_filter_object` (Block Set, Max: 8000) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_string`. The default value is `[0.0.0.0/0 ::/0]` (see [below for nested schema](#nestedblock--grafana_user_config--ip_filter_object))
- `ip_filter_string` (Set of String) Allow incoming connections from CIDR address block, e.g. `10.20.0.0/16`. The field conflicts with `ip_filter` and `ip_filter_object`. The default value is `[0.0.0.0/0 ::/0]`.
- `metrics_disable_total_stats` (Boolean) Do not collect the `grafana_stat_total_*` and `grafana_stat_totals_*` metrics, which require periodic database queries. Defaults to true, unless `metrics_enabled` is set.
- `metrics_enabled` (Boolean) Enable Grafana's /metrics endpoint.
- `oauth_allow_insecure_email_lookup` (Boolean) Enforce user lookup based on email instead of the unique ID provided by the IdP. This setup introduces significant security risks, such as potential phishing, spoofing, and other data breaches.
- `private_access` (Block List, Max: 1) Allow access to selected service ports from private networks (see [below for nested schema](#nestedblock--grafana_user_config--private_access))
- `privatelink_access` (Block List, Max: 1) Allow access to selected service components through Privatelink (see [below for nested schema](#nestedblock--grafana_user_config--privatelink_access))
- `project_to_fork_from` (String) Name of another project to fork a service from. This has effect only when a new service is being created. Maximum length: `63`. Must match pattern: `^[a-z][-a-z0-9]{0,63}$|^$`. Example: `anotherprojectname`. Changing this property forces recreation of the resource.
- `public_access` (Block List, Max: 1) Allow access to selected service ports from the public Internet (see [below for nested schema](#nestedblock--grafana_user_config--public_access))
- `recovery_basebackup_name` (String) Name of the basebackup to restore in forked service. Maximum length: `128`. Must match pattern: `^[a-zA-Z0-9-_:.]+$`. Example: `backup-20191112t091354293891z`.
- `service_log` (Boolean) Store logs for the service so that they are available in the HTTP API and console.
- `service_to_fork_from` (String) Name of another service to fork from. This has effect only when a new service is being created. Maximum length: `64`. Must match pattern: `^[a-z][-a-z0-9]{0,63}$|^$`. Example: `anotherservicename`. Changing this property forces recreation of the resource.
- `smtp_server` (Block List, Max: 1) SMTP server settings (see [below for nested schema](#nestedblock--grafana_user_config--smtp_server))
- `static_ips` (Boolean) Use static public IP addresses.
- `unified_alerting_enabled` (Boolean) Enable or disable Grafana unified alerting functionality. By default this is enabled and any legacy alerts will be migrated on upgrade to Grafana 9+. To stay on legacy alerting, set `unified_alerting_enabled` to false and `alerting_enabled` to true. See https://grafana.com/docs/grafana/latest/alerting/ for more details.
- `user_auto_assign_org` (Boolean) Auto-assign new users on signup to main organization. Defaults to false.
- `user_auto_assign_org_role` (String) Set role for new signups. Defaults to Viewer. The possible values are `Admin`, `Editor` and `Viewer`.
- `viewers_can_edit` (Boolean) Users with view-only permission can edit but not save dashboards.
- `wal` (Boolean) Setting to enable/disable Write-Ahead Logging. The default value is false (disabled).

<a id="nestedblock--grafana_user_config--auth_azuread"></a>
### Nested Schema for `grafana_user_config.auth_azuread`

Required:

- `auth_url` (String) Authorization URL. Maximum length: `2048`. Example: `https://login.microsoftonline.com/<AZURE_TENANT_ID>/oauth2/v2.0/authorize`.
- `client_id` (String) Client ID from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `b1ba0bf54a4c2c0a1c29`.
- `client_secret` (String, Sensitive) Client secret from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `bfa6gea4f129076761dcba8ce5e1e406bd83af7b`.
- `token_url` (String) Token URL. Maximum length: `2048`. Example: `https://login.microsoftonline.com/<AZURE_TENANT_ID>/oauth2/v2.0/token`.

Optional:

- `allow_sign_up` (Boolean) Automatically sign-up users on successful sign-in.
- `allowed_domains` (List of String) Allowed domains.
- `allowed_groups` (List of String) Require users to belong to one of given groups.
- `org_mapping` (List of String) Map Azure AD groups to Grafana organizations and roles. Each entry is `<group object ID>:<organization ID>:<role>`. Use `*` as the group to match all users, or as the organization to match all organizations. The role defaults to Viewer. Users matching at least one entry are removed from organizations they are not mapped to.
- `skip_org_role_sync` (Boolean) Stop automatically syncing user organizations and roles at sign-in.


<a id="nestedblock--grafana_user_config--auth_generic_oauth"></a>
### Nested Schema for `grafana_user_config.auth_generic_oauth`

Required:

- `api_url` (String) API URL. Maximum length: `2048`. Example: `https://yourprovider.com/api`.
- `auth_url` (String) Authorization URL. Maximum length: `2048`. Example: `https://yourprovider.com/oauth/authorize`.
- `client_id` (String) Client ID from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `b1ba0bf54a4c2c0a1c29`.
- `client_secret` (String, Sensitive) Client secret from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `bfa6gea4f129076761dcba8ce5e1e406bd83af7b`.
- `token_url` (String) Token URL. Maximum length: `2048`. Example: `https://yourprovider.com/oauth/token`.

Optional:

- `allow_sign_up` (Boolean) Automatically sign-up users on successful sign-in.
- `allowed_domains` (List of String) Allowed domains.
- `allowed_organizations` (List of String) Require user to be member of one of the listed organizations.
- `auto_login` (Boolean) Allow users to bypass the login screen and automatically log in.
- `name` (String) Name of the OAuth integration. Maximum length: `128`. Example: `My authentication`.
- `scopes` (List of String) OAuth scopes.
- `use_refresh_token` (Boolean) Set to true to use refresh token and check access token expiration.


<a id="nestedblock--grafana_user_config--auth_github"></a>
### Nested Schema for `grafana_user_config.auth_github`

Required:

- `client_id` (String) Client ID from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `b1ba0bf54a4c2c0a1c29`.
- `client_secret` (String, Sensitive) Client secret from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `bfa6gea4f129076761dcba8ce5e1e406bd83af7b`.

Optional:

- `allow_sign_up` (Boolean) Automatically sign-up users on successful sign-in.
- `allowed_organizations` (List of String) Require users to belong to one of given organizations.
- `auto_login` (Boolean) Allow users to bypass the login screen and automatically log in.
- `skip_org_role_sync` (Boolean) Stop automatically syncing user roles.
- `team_ids` (List of Number) Require users to belong to one of given team IDs.


<a id="nestedblock--grafana_user_config--auth_gitlab"></a>
### Nested Schema for `grafana_user_config.auth_gitlab`

Required:

- `allowed_groups` (List of String) Require users to belong to one of given groups.
- `client_id` (String) Client ID from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `b1ba0bf54a4c2c0a1c29`.
- `client_secret` (String, Sensitive) Client secret from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `bfa6gea4f129076761dcba8ce5e1e406bd83af7b`.

Optional:

- `allow_sign_up` (Boolean) Automatically sign-up users on successful sign-in.
- `api_url` (String) This only needs to be set when using self hosted GitLab. Maximum length: `2048`. Example: `https://gitlab.com/api/v4`.
- `auth_url` (String) This only needs to be set when using self hosted GitLab. Maximum length: `2048`. Example: `https://gitlab.com/oauth/authorize`.
- `token_url` (String) This only needs to be set when using self hosted GitLab. Maximum length: `2048`. Example: `https://gitlab.com/oauth/token`.


<a id="nestedblock--grafana_user_config--auth_google"></a>
### Nested Schema for `grafana_user_config.auth_google`

Required:

- `allowed_domains` (List of String) Domains allowed to sign-in to this Grafana.
- `client_id` (String) Client ID from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `b1ba0bf54a4c2c0a1c29`.
- `client_secret` (String, Sensitive) Client secret from provider. Maximum length: `1024`. Must match pattern: `^[\040-\176]+$`. Example: `bfa6gea4f129076761dcba8ce5e1e406bd83af7b`.

Optional:

- `allow_sign_up` (Boolean) Automatically sign-up users on successful sign-in.


<a id="nestedblock--grafana_user_config--date_formats"></a>
### Nested Schema for `grafana_user_config.date_formats`

Optional:

- `default_timezone` (String) Default time zone for user preferences. Value `browser` uses browser local time zone. Maximum length: `64`. Must match pattern: `(?i)^([a-zA-Z_]+/){1,2}[a-zA-Z_-]+$|^(Etc/)?(UTC|GMT)([+-](\d){1,2})?$|^(Factory)$|^(browser)$`. Example: `Europe/Helsinki`.
- `full_date` (String) Moment.js style format string for cases where full date is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `YYYY MM DD`.
- `interval_day` (String) Moment.js style format string used when a time requiring day accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `MM/DD`.
- `interval_hour` (String) Moment.js style format string used when a time requiring hour accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `MM/DD HH:mm`.
- `interval_minute` (String) Moment.js style format string used when a time requiring minute accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `HH:mm`.
- `interval_month` (String) Moment.js style format string used when a time requiring month accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `YYYY-MM`.
- `interval_second` (String) Moment.js style format string used when a time requiring second accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `HH:mm:ss`.
- `interval_year` (String) Moment.js style format string used when a time requiring year accuracy is shown. Maximum length: `128`. Must match pattern: `^(([Hh]mm(ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[o|w]?|W[o|W]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|y{2,4}|yo?|gg(ggg?)?|GG(GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|[-+/T,;.: ]?)*)$`. Example: `YYYY`.


<a id="nestedblock--grafana_user_config--external_image_storage"></a>
### Nested Schema for `grafana_user_config.external_image_storage`

Required:

- `access_key` (String) S3 access key. Requires permissions to the S3 bucket for the s3:PutObject and s3:PutObjectAcl actions. Maximum length: `4096`. Must match pattern: `^[A-Z0-9]+$`. Example: `AAAAAAAAAAAAAAAAAAA`.
- `bucket_url` (String) Bucket URL for S3. Maximum length: `2048`. Example: `https://grafana.s3-ap-southeast-2.amazonaws.com/`.
- `provider` (String) External image store provider. The possible value is `s3`.
- `secret_key` (String, Sensitive) S3 secret key. Maximum length: `4096`. Must match pattern: `^[A-Za-z0-9/+=]+$`. Example: `AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA`.


<a id="nestedblock--grafana_user_config--ip_filter_object"></a>
### Nested Schema for `grafana_user_config.ip_filter_object`

Required:

- `network` (String) CIDR address block. Maximum length: `43`. Example: `10.20.0.0/16`.

Optional:

- `description` (String) Description for IP filter list entry. Maximum length: `1024`. Example: `Production service IP range`.


<a id="nestedblock--grafana_user_config--private_access"></a>
### Nested Schema for `grafana_user_config.private_access`

Optional:

- `grafana` (Boolean) Allow clients to connect to grafana with a DNS name that always resolves to the service's private IP addresses. Only available in certain network locations.


<a id="nestedblock--grafana_user_config--privatelink_access"></a>
### Nested Schema for `grafana_user_config.privatelink_access`

Optional:

- `grafana` (Boolean) Enable grafana.


<a id="nestedblock--grafana_user_config--public_access"></a>
### Nested Schema for `grafana_user_config.public_access`

Optional:

- `grafana` (Boolean) Allow clients to connect to grafana from the public internet for service nodes that are in a project VPC or another type of private network.


<a id="nestedblock--grafana_user_config--smtp_server"></a>
### Nested Schema for `grafana_user_config.smtp_server`

Required:

- `from_address` (String) Address used for sending emails. Maximum length: `254`. Example: `yourgrafanauser@yourdomain.example.com`.
- `host` (String) Server hostname or IP. Maximum length: `255`. Example: `smtp.example.com`.
- `port` (Number) SMTP server port. Value must be between `1` and `65535`. Example: `25`.

Optional:

- `from_name` (String) Name used in outgoing emails, defaults to Grafana. Maximum length: `128`. Must match pattern: `^[^\x00-\x1F]+$`.
- `password` (String, Sensitive) Password for SMTP authentication. Maximum length: `255`. Must match pattern: `^[^\x00-\x1F]+$`. Example: `ein0eemeev5eeth3Ahfu`.
- `skip_verify` (Boolean) Skip verifying server certificate. Defaults to false.
- `starttls_policy` (String) Either OpportunisticStartTLS, MandatoryStartTLS or NoStartTLS. Default is OpportunisticStartTLS. The possible values are `MandatoryStartTLS`, `NoStartTLS` and `OpportunisticStartTLS`.
- `username` (String) Username for SMTP authentication. Maximum length: `255`. Must match pattern: `^[^\x00-\x1F]+$`. Example: `smtpuser`.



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
- `deployment_state` (String) Whether the platform serves this port as it is configured. This is a value specific to the `application` service component. `not_deployed`: the platform has no port with this number and protocol, so the host and redirect URIs are those of an earlier deployment. `stale`: the platform has the port, but a custom domain was added or removed since. Both last until the platform has applied the change: while the application is being updated, or, after a change made while it is powered off, until it is powered on. A powered-off application keeps the state the platform last reported, so a port unchanged since is `deployed`. The possible values are `deployed`, `not_deployed` and `stale`.
- `host` (String) Host name for connecting to the service component.
- `kafka_authentication_method` (String) Kafka authentication method. This is a value specific to the `kafka` service component. The possible values are `certificate` and `sasl`.
- `kafka_ssl_ca` (String) Kafka certificate used. The possible values are `letsencrypt` and `project_ca`.
- `port` (Number) Port number for connecting to the service component.
- `privatelink_connection_id` (String) Privatelink connection ID.
- `route` (String) Network access route. The possible values are `dynamic`, `private`, `privatelink` and `public`.
- `ssl` (Boolean) Whether the endpoint is encrypted or accepts plaintext. By default endpoints are always encrypted and this property is only included for service components they may disable encryption.
- `usage` (String) DNS usage name. The possible values are `disaster_recovery`, `ha_replica`, `node`, `primary`, `replica` and `shard`.


<a id="nestedatt--grafana"></a>
### Nested Schema for `grafana`

Read-Only:

- `uris` (List of String, Sensitive) Grafana server URIs.

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
terraform import aiven_grafana.example PROJECT/SERVICE_NAME
```

With Terraform 1.12 or later, you can also import using resource identity:

```terraform
import {
  to = aiven_grafana.example
  identity = {
    project      = "PROJECT"
    service_name = "SERVICE_NAME"
  }
}
```
