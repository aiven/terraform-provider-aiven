# `aiven_grafana`: IP filter changed outside Terraform

IP filter objects with a field changed, a field added, an object added and an object removed outside
Terraform. The objects are a set, and the update sends it whole. The ids in the titles are the rows
of `internal/protocore/PLAN.md`.

1. [Create with strings](#1-create-with-strings)
2. [F4: switch to objects](#2-f4-switch-to-objects)
3. [Change a description behind Terraform's back](#3-change-a-description-behind-terraforms-back)
4. [I12: restore the description](#4-i12-restore-the-description)
5. [Add a description behind Terraform's back](#5-add-a-description-behind-terraforms-back)
6. [I14: remove the added description](#6-i14-remove-the-added-description)
7. [Add an object behind Terraform's back](#7-add-an-object-behind-terraforms-back)
8. [I15: remove the added object](#8-i15-remove-the-added-object)
9. [Remove an object behind Terraform's back](#9-remove-an-object-behind-terraforms-back)
10. [I16: restore the removed object](#10-i16-restore-the-removed-object)
11. [Destroy](#11-destroy)

## 1. Create with strings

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

  grafana_user_config {
    ip_filter_string = ["10.0.0.0/8", "192.168.0.0/16"]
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
state: aiven_grafana.foo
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
  grafana_user_config.0.ip_filter_string.0 = "10.0.0.0/8"
  grafana_user_config.0.ip_filter_string.1 = "192.168.0.0/16"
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
  disk_space_cap = "10GiB"
  disk_space_default = "2GiB"
  disk_space_step = "1GiB"
  disk_space_used = "2GiB"
  grafana.0.uris.0 = <sensitive>
  grafana_user_config.0.grafana_version = <set>
  grafana_user_config.0.ip_filter.0 = "10.0.0.0/8"
  grafana_user_config.0.ip_filter.1 = "192.168.0.0/16"
  grafana_user_config.0.ip_filter_object.0.network = "10.0.0.0/8"
  grafana_user_config.0.ip_filter_object.1.network = "192.168.0.0/16"
  grafana_user_config.0.ip_filter_string.0 = "10.0.0.0/8"
  grafana_user_config.0.ip_filter_string.1 = "192.168.0.0/16"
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
    "ip_filter": [
      "10.0.0.0/8",
      "192.168.0.0/16"
    ]
  }
}
```

</details>

## 2. F4: switch to objects

Both options set the same API field: the update sends the objects only.

```console
$ terraform apply
```

```diff
 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
-    ip_filter_string = ["10.0.0.0/8", "192.168.0.0/16"]
+    ip_filter_object {
+      network     = "10.0.0.0/8"
+      description = "office"
+    }
+
+    ip_filter_object {
+      network = "172.16.0.0/12"
+    }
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
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].ip_filter_object[0].description: null -> "office"
  grafana_user_config[0].ip_filter_object[0].network: null -> "10.0.0.0/8"
  grafana_user_config[0].ip_filter_object[1].network: null -> "172.16.0.0/12"
  grafana_user_config[0].ip_filter_string[0]: "10.0.0.0/8" -> (known after apply)
  grafana_user_config[0].ip_filter_string[1]: "192.168.0.0/16" -> (known after apply)
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
state: aiven_grafana.foo
+ grafana_user_config.0.ip_filter_object.0.description = "office"
+ grafana_user_config.0.ip_filter_object.0.network = "10.0.0.0/8"
+ grafana_user_config.0.ip_filter_object.1.network = "172.16.0.0/12"
- grafana_user_config.0.ip_filter_string.0 = "10.0.0.0/8"
- grafana_user_config.0.ip_filter_string.1 = "192.168.0.0/16"
state: data.aiven_grafana.foo
- grafana_user_config.0.ip_filter.1 = "192.168.0.0/16"
+ grafana_user_config.0.ip_filter.1 = "172.16.0.0/12"
+ grafana_user_config.0.ip_filter_object.0.description = "office"
- grafana_user_config.0.ip_filter_object.1.network = "192.168.0.0/16"
+ grafana_user_config.0.ip_filter_object.1.network = "172.16.0.0/12"
- grafana_user_config.0.ip_filter_string.1 = "192.168.0.0/16"
+ grafana_user_config.0.ip_filter_string.1 = "172.16.0.0/12"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${grafana}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "ip_filter": [
      {
        "description": "office",
        "network": "10.0.0.0/8"
      },
      {
        "network": "172.16.0.0/12"
      }
    ]
  }
}
```

</details>

## 3. Change a description behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${grafana} {"user_config": {"ip_filter": [{"network": "10.0.0.0/8", "description": "changed outside"}, {"network": "172.16.0.0/12"}]}}
```

## 4. I12: restore the description

```console
$ terraform apply
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].ip_filter_object[0].description: "changed outside" -> "office"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${grafana}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "ip_filter": [
      {
        "description": "office",
        "network": "10.0.0.0/8"
      },
      {
        "network": "172.16.0.0/12"
      }
    ]
  }
}
```

</details>

## 5. Add a description behind Terraform's back

The object has no description in the config.

```console
$ api PUT /v1/project/${project}/service/${grafana} {"user_config": {"ip_filter": [{"network": "10.0.0.0/8", "description": "office"}, {"network": "172.16.0.0/12", "description": "added outside"}]}}
```

## 6. I14: remove the added description

A set keeps every field the API returns, so the plan shows this one. The update sends the object
without it.

```console
$ terraform apply
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].ip_filter_object[0].description: "added outside" -> "office"
  grafana_user_config[0].ip_filter_object[0].network: "172.16.0.0/12" -> "10.0.0.0/8"
  grafana_user_config[0].ip_filter_object[1].description: "office" -> (known after apply)
  grafana_user_config[0].ip_filter_object[1].network: "10.0.0.0/8" -> "172.16.0.0/12"
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${grafana}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "ip_filter": [
      {
        "description": "office",
        "network": "10.0.0.0/8"
      },
      {
        "network": "172.16.0.0/12"
      }
    ]
  }
}
```

</details>

## 7. Add an object behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${grafana} {"user_config": {"ip_filter": [{"network": "10.0.0.0/8", "description": "office"}, {"network": "172.16.0.0/12"}, {"network": "192.168.0.0/16", "description": "extra"}]}}
```

## 8. I15: remove the added object

```console
$ terraform apply
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].ip_filter_object[0].description: "extra" -> "office"
  grafana_user_config[0].ip_filter_object[0].network: "192.168.0.0/16" -> "10.0.0.0/8"
  grafana_user_config[0].ip_filter_object[1].description: "office" -> null
  grafana_user_config[0].ip_filter_object[1].network: "10.0.0.0/8" -> "172.16.0.0/12"
  grafana_user_config[0].ip_filter_object[2].network: "172.16.0.0/12" -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${grafana}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "ip_filter": [
      {
        "description": "office",
        "network": "10.0.0.0/8"
      },
      {
        "network": "172.16.0.0/12"
      }
    ]
  }
}
```

</details>

## 9. Remove an object behind Terraform's back

```console
$ api PUT /v1/project/${project}/service/${grafana} {"user_config": {"ip_filter": [{"network": "10.0.0.0/8", "description": "office"}]}}
```

## 10. I16: restore the removed object

```console
$ terraform apply
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].ip_filter_object[1].network: null -> "172.16.0.0/12"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${grafana}</code></summary>

```json
{
  "cloud": "google-europe-west1",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "powered": true,
  "project_vpc_id": null,
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {
    "ip_filter": [
      {
        "description": "office",
        "network": "10.0.0.0/8"
      },
      {
        "network": "172.16.0.0/12"
      }
    ]
  }
}
```

</details>

## 11. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${grafana}
```
