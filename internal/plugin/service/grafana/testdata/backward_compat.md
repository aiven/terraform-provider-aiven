# `aiven_grafana`: backward compatibility

Services created with v4.67.0, the last release with the SDKv2 resource, applied with the current
provider. The configured options and the empty tag value don't change. The user config that SDKv2
stored for a service without one is dropped, and its hosts and credentials stay known. The API picks
the bare service's maintenance window, which doesn't change either.

1. [Create with v4.67.0](#1-create-with-v4670)
2. [Apply with the current provider](#2-apply-with-the-current-provider)
3. [Destroy](#3-destroy)

## 1. Create with v4.67.0

```console
$ terraform apply -provider=4.67.0
```

```hcl
resource "aiven_grafana" "full" {
  project                 = "${project}"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-1"
  service_name            = "${full}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  tag {
    key   = "test"
    value = "val"
  }

  tag {
    key   = "empty"
    value = ""
  }

  grafana_user_config {
    alerting_enabled = true

    public_access {
      grafana = true
    }
  }
}

resource "aiven_grafana" "bare" {
  project      = "${project}"
  cloud_name   = "google-europe-west1"
  plan         = "startup-1"
  service_name = "${bare}"
}
```

```diff output
plan: + create aiven_grafana.bare
plan: + create aiven_grafana.full
state: aiven_grafana.bare
  cloud_name = "google-europe-west1"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-1>:443"
  components.0.host = <masked-1>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  disk_space_cap = "10GiB"
  disk_space_default = "2GiB"
  disk_space_step = "1GiB"
  disk_space_used = "2GiB"
  grafana.0.uris.0 = <sensitive>
  grafana_user_config.0.alerting_enabled = "false"
  grafana_user_config.0.alerting_max_annotations_to_keep = "0"
  grafana_user_config.0.allow_embedding = "false"
  grafana_user_config.0.auth_basic_enabled = "false"
  grafana_user_config.0.dashboard_previews_enabled = "false"
  grafana_user_config.0.dashboard_scenes_enabled = "false"
  grafana_user_config.0.dashboards_versions_to_keep = "0"
  grafana_user_config.0.dataproxy_send_user_header = "false"
  grafana_user_config.0.dataproxy_timeout = "0"
  grafana_user_config.0.disable_gravatar = "false"
  grafana_user_config.0.editors_can_admin = "false"
  grafana_user_config.0.grafana_version = <set>
  grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
  grafana_user_config.0.ip_filter.1 = "::/0"
  grafana_user_config.0.metrics_disable_total_stats = "false"
  grafana_user_config.0.metrics_enabled = "false"
  grafana_user_config.0.oauth_allow_insecure_email_lookup = "false"
  grafana_user_config.0.service_log = "false"
  grafana_user_config.0.static_ips = "false"
  grafana_user_config.0.unified_alerting_enabled = "false"
  grafana_user_config.0.user_auto_assign_org = "false"
  grafana_user_config.0.viewers_can_edit = "false"
  grafana_user_config.0.wal = "false"
  id = "${project}/${bare}"
  maintenance_window_dow = <set>
  maintenance_window_enabled = "true"
  maintenance_window_time = <set>
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${bare}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  termination_protection = "false"
state: aiven_grafana.full
  cloud_name = "google-europe-west1"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-2>:443"
  components.0.host = <masked-2>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "grafana"
  components.1.connection_uri = "<masked-3>:443"
  components.1.host = <masked-3>
  components.1.port = "443"
  components.1.route = "public"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "10GiB"
  disk_space_default = "2GiB"
  disk_space_step = "1GiB"
  disk_space_used = "2GiB"
  grafana.0.uris.0 = <sensitive>
  grafana_user_config.0.alerting_enabled = "true"
  grafana_user_config.0.alerting_max_annotations_to_keep = "0"
  grafana_user_config.0.allow_embedding = "false"
  grafana_user_config.0.auth_basic_enabled = "false"
  grafana_user_config.0.dashboard_previews_enabled = "false"
  grafana_user_config.0.dashboard_scenes_enabled = "false"
  grafana_user_config.0.dashboards_versions_to_keep = "0"
  grafana_user_config.0.dataproxy_send_user_header = "false"
  grafana_user_config.0.dataproxy_timeout = "0"
  grafana_user_config.0.disable_gravatar = "false"
  grafana_user_config.0.editors_can_admin = "false"
  grafana_user_config.0.grafana_version = <set>
  grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
  grafana_user_config.0.ip_filter.1 = "::/0"
  grafana_user_config.0.metrics_disable_total_stats = "false"
  grafana_user_config.0.metrics_enabled = "false"
  grafana_user_config.0.oauth_allow_insecure_email_lookup = "false"
  grafana_user_config.0.public_access.0.grafana = "true"
  grafana_user_config.0.service_log = "false"
  grafana_user_config.0.static_ips = "false"
  grafana_user_config.0.unified_alerting_enabled = "false"
  grafana_user_config.0.user_auto_assign_org = "false"
  grafana_user_config.0.viewers_can_edit = "false"
  grafana_user_config.0.wal = "false"
  id = "${project}/${full}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-2>
  service_name = "${full}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  tag.0.key = "empty"
  tag.1.key = "test"
  tag.1.value = "val"
  termination_protection = "false"
```

## 2. Apply with the current provider

```console
$ terraform apply
```

```diff output
plan: ~ update aiven_grafana.bare
  grafana_user_config[0].grafana_version: <set> -> null
  grafana_user_config[0].ip_filter[0]: "0.0.0.0/0" -> null
  grafana_user_config[0].ip_filter[1]: "::/0" -> null
  grafana_user_config[0].ip_filter_string[0]: "0.0.0.0/0" -> null
  grafana_user_config[0].ip_filter_string[1]: "::/0" -> null
  grafana_user_config[0].project_to_fork_from: "" -> null
  grafana_user_config[0].service_to_fork_from: "" -> null
  state: <set> -> (known after apply)
state: aiven_grafana.bare
- grafana_user_config.0.alerting_enabled = "false"
- grafana_user_config.0.alerting_max_annotations_to_keep = "0"
- grafana_user_config.0.allow_embedding = "false"
- grafana_user_config.0.auth_basic_enabled = "false"
- grafana_user_config.0.dashboard_previews_enabled = "false"
- grafana_user_config.0.dashboard_scenes_enabled = "false"
- grafana_user_config.0.dashboards_versions_to_keep = "0"
- grafana_user_config.0.dataproxy_send_user_header = "false"
- grafana_user_config.0.dataproxy_timeout = "0"
- grafana_user_config.0.disable_gravatar = "false"
- grafana_user_config.0.editors_can_admin = "false"
- grafana_user_config.0.grafana_version = <set>
- grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
- grafana_user_config.0.ip_filter.1 = "::/0"
- grafana_user_config.0.metrics_disable_total_stats = "false"
- grafana_user_config.0.metrics_enabled = "false"
- grafana_user_config.0.oauth_allow_insecure_email_lookup = "false"
- grafana_user_config.0.service_log = "false"
- grafana_user_config.0.static_ips = "false"
- grafana_user_config.0.unified_alerting_enabled = "false"
- grafana_user_config.0.user_auto_assign_org = "false"
- grafana_user_config.0.viewers_can_edit = "false"
- grafana_user_config.0.wal = "false"
state: aiven_grafana.full
- grafana_user_config.0.alerting_max_annotations_to_keep = "0"
- grafana_user_config.0.allow_embedding = "false"
- grafana_user_config.0.auth_basic_enabled = "false"
- grafana_user_config.0.dashboard_previews_enabled = "false"
- grafana_user_config.0.dashboard_scenes_enabled = "false"
- grafana_user_config.0.dashboards_versions_to_keep = "0"
- grafana_user_config.0.dataproxy_send_user_header = "false"
- grafana_user_config.0.dataproxy_timeout = "0"
- grafana_user_config.0.disable_gravatar = "false"
- grafana_user_config.0.editors_can_admin = "false"
- grafana_user_config.0.metrics_disable_total_stats = "false"
- grafana_user_config.0.metrics_enabled = "false"
- grafana_user_config.0.oauth_allow_insecure_email_lookup = "false"
- grafana_user_config.0.service_log = "false"
- grafana_user_config.0.static_ips = "false"
- grafana_user_config.0.unified_alerting_enabled = "false"
- grafana_user_config.0.user_auto_assign_org = "false"
- grafana_user_config.0.viewers_can_edit = "false"
- grafana_user_config.0.wal = "false"
```

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${bare}
api: ServiceDelete DELETE /v1/project/${project}/service/${full}
```
