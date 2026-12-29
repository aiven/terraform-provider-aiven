# `aiven_grafana`: basic

Create a service with a tag and user config, read it back through the data source and import it.
Renaming the service replaces it. Then set `cmk_id` on the replacement.

1. [Create](#1-create)
2. [Import it](#2-import-it)
3. [Rename it with a custom IP filter](#3-rename-it-with-a-custom-ip-filter)
4. [Set `cmk_id` to the zero UUID](#4-set-cmk_id-to-the-zero-uuid)
5. [Destroy](#5-destroy)

## 1. Create

The resource keeps the configured options only: the data source shows the IP filter the API sets
by default.

```console
$ terraform apply
```

```hcl
resource "aiven_grafana" "foo" {
  project                 = "${project}"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-1"
  service_name            = "${grafana}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  tag {
    key   = "test"
    value = "val"
  }

  grafana_user_config {
    alerting_enabled = true

    public_access {
      grafana = true
    }
  }
}

data "aiven_grafana" "foo" {
  project      = aiven_grafana.foo.project
  service_name = aiven_grafana.foo.service_name
}
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: + create aiven_grafana.foo
api: ServiceCreate POST /v1/project/${project}/service {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{"test":"val"}}
state: aiven_grafana.foo
  cloud_name = "google-europe-west1"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-1>:443"
  components.0.host = <masked-1>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "grafana"
  components.1.connection_uri = "<masked-2>:443"
  components.1.host = <masked-2>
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
  grafana_user_config.0.public_access.0.grafana = "true"
  id = "${project}/${grafana}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${grafana}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  tag.0.key = "test"
  tag.0.value = "val"
  termination_protection = "false"
state: data.aiven_grafana.foo
  cloud_name = "google-europe-west1"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-1>:443"
  components.0.host = <masked-1>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "grafana"
  components.1.connection_uri = "<masked-2>:443"
  components.1.host = <masked-2>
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
  grafana_user_config.0.grafana_version = <set>
  grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
  grafana_user_config.0.ip_filter.1 = "::/0"
  grafana_user_config.0.ip_filter_object.0.network = "0.0.0.0/0"
  grafana_user_config.0.ip_filter_object.1.network = "::/0"
  grafana_user_config.0.ip_filter_string.0 = "0.0.0.0/0"
  grafana_user_config.0.ip_filter_string.1 = "::/0"
  grafana_user_config.0.public_access.0.grafana = "true"
  id = "${project}/${grafana}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${grafana}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  tag.0.key = "test"
  tag.0.value = "val"
  termination_protection = "false"
```

<details><summary><code>ServiceCreate POST /v1/project/${project}/service</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "project_vpc_id": null,
  "service_integrations": [],
  "service_name": "${grafana}",
  "service_type": "grafana",
  "static_ips": [],
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "alerting_enabled": true,
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 2. Import it

```console
$ terraform import aiven_grafana.foo
```

```diff output
import: aiven_grafana ${project}/${grafana}
  cloud_name = "google-europe-west1"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-1>:443"
  components.0.host = <masked-1>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  components.1.component = "grafana"
  components.1.connection_uri = "<masked-2>:443"
  components.1.host = <masked-2>
  components.1.port = "443"
  components.1.route = "public"
  components.1.ssl = "true"
  components.1.usage = "primary"
  disk_space_cap = "10GiB"
  disk_space_default = "2GiB"
  disk_space_step = "1GiB"
  disk_space_used = "2GiB"
  grafana.0.uris.0 = <sensitive>
  id = "${project}/${grafana}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-1>
  service_name = "${grafana}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  tag.0.key = "test"
  tag.0.value = "val"
  termination_protection = "false"
```

## 3. Rename it with a custom IP filter

```console
$ terraform apply
```

```diff
 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
-  service_name            = "${grafana}"
+  service_name            = "${renamed}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   tag {
     key   = "test"
     value = "val"
   }

   grafana_user_config {
     alerting_enabled = true
+    ip_filter        = ["130.27.80.0/24"]

     public_access {
       grafana = true
     }
   }
 }

 data "aiven_grafana" "foo" {
   project      = aiven_grafana.foo.project
   service_name = aiven_grafana.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: -/+ replace aiven_grafana.foo
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  components[1].component: "grafana" -> (known after apply)
  components[1].connection_uri: "<masked-2>:443" -> (known after apply)
  components[1].host: <masked-2> -> (known after apply)
  components[1].port: 443 -> (known after apply)
  components[1].privatelink_connection_id: "" -> (known after apply)
  components[1].route: "public" -> (known after apply)
  components[1].ssl: true -> (known after apply)
  components[1].usage: "primary" -> (known after apply)
  disk_space_cap: "10GiB" -> (known after apply)
  disk_space_default: "2GiB" -> (known after apply)
  disk_space_step: "1GiB" -> (known after apply)
  disk_space_used: "2GiB" -> (known after apply)
  grafana[0].uris[0]: <sensitive> -> (known after apply)
  grafana_user_config[0].ip_filter[0]: null -> "130.27.80.0/24"
  id: "${project}/${grafana}" -> (known after apply)
  maintenance_window_enabled: true -> (known after apply)
  service_host: <masked-1> -> (known after apply)
  service_name: "${grafana}" -> "${renamed}" (forces replacement)
  service_password: <sensitive> -> (known after apply)
  service_port: 443 -> (known after apply)
  service_uri: <sensitive> -> (known after apply)
  service_username: "avnadmin" -> (known after apply)
  state: <set> -> (known after apply)
api: ServiceCreate POST /v1/project/${project}/service {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${renamed}/tags {"tags":{"test":"val"}}
api: ServiceDelete DELETE /v1/project/${project}/service/${grafana}
state: aiven_grafana.foo
- components.0.connection_uri = "<masked-1>:443"
+ components.0.connection_uri = "<masked-3>:443"
- components.0.host = <masked-1>
+ components.0.host = <masked-3>
- components.1.connection_uri = "<masked-2>:443"
+ components.1.connection_uri = "<masked-4>:443"
- components.1.host = <masked-2>
+ components.1.host = <masked-4>
+ grafana_user_config.0.ip_filter.0 = "130.27.80.0/24"
- id = "${project}/${grafana}"
+ id = "${project}/${renamed}"
- service_host = <masked-1>
+ service_host = <masked-3>
- service_name = "${grafana}"
+ service_name = "${renamed}"
state: data.aiven_grafana.foo
- components.0.connection_uri = "<masked-1>:443"
+ components.0.connection_uri = "<masked-3>:443"
- components.0.host = <masked-1>
+ components.0.host = <masked-3>
- components.1.connection_uri = "<masked-2>:443"
+ components.1.connection_uri = "<masked-4>:443"
- components.1.host = <masked-2>
+ components.1.host = <masked-4>
- grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter.0 = "130.27.80.0/24"
- grafana_user_config.0.ip_filter.1 = "::/0"
- grafana_user_config.0.ip_filter_object.0.network = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter_object.0.network = "130.27.80.0/24"
- grafana_user_config.0.ip_filter_object.1.network = "::/0"
- grafana_user_config.0.ip_filter_string.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter_string.0 = "130.27.80.0/24"
- grafana_user_config.0.ip_filter_string.1 = "::/0"
- id = "${project}/${grafana}"
+ id = "${project}/${renamed}"
- service_host = <masked-1>
+ service_host = <masked-3>
- service_name = "${grafana}"
+ service_name = "${renamed}"
```

<details><summary><code>ServiceCreate POST /v1/project/${project}/service</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "project_vpc_id": null,
  "service_integrations": [],
  "service_name": "${renamed}",
  "service_type": "grafana",
  "static_ips": [],
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "alerting_enabled": true,
    "ip_filter": [
      "130.27.80.0/24"
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 4. Set `cmk_id` to the zero UUID

The zero UUID tells Aiven to detach the customer-managed key. Since this service has none,
the provider records the UUID in Terraform state without updating the service.

```console
$ terraform apply
```

```diff
 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${renamed}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"
+  cmk_id                  = "00000000-0000-0000-0000-000000000000"

   tag {
     key   = "test"
     value = "val"
   }

   grafana_user_config {
     alerting_enabled = true
     ip_filter        = ["130.27.80.0/24"]

     public_access {
       grafana = true
     }
   }
 }

 data "aiven_grafana" "foo" {
   project      = aiven_grafana.foo.project
   service_name = aiven_grafana.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  cmk_id: null -> "00000000-0000-0000-0000-000000000000"
  state: <set> -> (known after apply)
state: aiven_grafana.foo
+ cmk_id = "00000000-0000-0000-0000-000000000000"
```

## 5. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${renamed}
```
