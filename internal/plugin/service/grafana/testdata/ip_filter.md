# `aiven_grafana`: IP filter

The API sets `["0.0.0.0/0", "::/0"]` when the config has no IP filter, and older providers set
`["0.0.0.0/0"]`. Removing either from the config keeps it, any other list plans a change.

1. [Create without an IP filter](#1-create-without-an-ip-filter)
2. [Set the default IP filter](#2-set-the-default-ip-filter)
3. [Plan without the IPv4 network](#3-plan-without-the-ipv4-network)
4. [Plan without the IPv6 network](#4-plan-without-the-ipv6-network)
5. [Plan an empty IP filter](#5-plan-an-empty-ip-filter)
6. [Add a network](#6-add-a-network)
7. [Plan two networks that aren't the default](#7-plan-two-networks-that-arent-the-default)
8. [Set the old default IP filter](#8-set-the-old-default-ip-filter)
9. [Remove the old default IP filter](#9-remove-the-old-default-ip-filter)
10. [Set an IP filter that isn't a default](#10-set-an-ip-filter-that-isnt-a-default)
11. [Remove it](#11-remove-it)
12. [Destroy](#12-destroy)

## 1. Create without an IP filter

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
    alerting_enabled = true

    public_access {
      grafana = true
    }
  }
}
```

```diff output
plan: + create aiven_grafana.foo
api: ServiceCreate POST /v1/project/${project}/service {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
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

## 2. Set the default IP filter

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
     alerting_enabled = true
+    ip_filter        = ["0.0.0.0/0", "::/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[0]: null -> "0.0.0.0/0"
  grafana_user_config[0].ip_filter[1]: null -> "::/0"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
+ grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter.1 = "::/0"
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
    "alerting_enabled": true,
    "ip_filter": [
      "0.0.0.0/0",
      "::/0"
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 3. Plan without the IPv4 network

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "::/0"]
+    ip_filter        = ["::/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[0]: "0.0.0.0/0" -> "::/0"
  grafana_user_config[0].ip_filter[1]: "::/0" -> null
  state: <set> -> (known after apply)
```

## 4. Plan without the IPv6 network

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "::/0"]
+    ip_filter        = ["0.0.0.0/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[1]: "::/0" -> null
  state: <set> -> (known after apply)
```

## 5. Plan an empty IP filter

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "::/0"]
+    ip_filter        = []

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[0]: "0.0.0.0/0" -> null
  grafana_user_config[0].ip_filter[1]: "::/0" -> null
  state: <set> -> (known after apply)
```

## 6. Add a network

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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "::/0"]
+    ip_filter        = ["0.0.0.0/0", "127.0.0.1/32", "::/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[1]: "::/0" -> "127.0.0.1/32"
  grafana_user_config[0].ip_filter[2]: null -> "::/0"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter.1 = "::/0"
+ grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
+ grafana_user_config.0.ip_filter.2 = "::/0"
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
    "alerting_enabled": true,
    "ip_filter": [
      "0.0.0.0/0",
      "127.0.0.1/32",
      "::/0"
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 7. Plan two networks that aren't the default

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "127.0.0.1/32", "::/0"]
+    ip_filter        = ["0.0.0.0/0", "127.0.0.1/32"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[2]: "::/0" -> null
  state: <set> -> (known after apply)
```

## 8. Set the old default IP filter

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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0", "127.0.0.1/32", "::/0"]
+    ip_filter        = ["0.0.0.0/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[1]: "127.0.0.1/32" -> null
  grafana_user_config[0].ip_filter[2]: "::/0" -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
- grafana_user_config.0.ip_filter.2 = "::/0"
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
    "alerting_enabled": true,
    "ip_filter": [
      "0.0.0.0/0"
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 9. Remove the old default IP filter

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: no changes
```

## 10. Set an IP filter that isn't a default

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
     alerting_enabled = true
-    ip_filter        = ["0.0.0.0/0"]
+    ip_filter        = ["::/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[0]: "0.0.0.0/0" -> "::/0"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter.0 = "::/0"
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
    "alerting_enabled": true,
    "ip_filter": [
      "::/0"
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 11. Remove it

```console
$ terraform plan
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
     alerting_enabled = true
-    ip_filter        = ["::/0"]

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: ~ update aiven_grafana.foo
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
  grafana_user_config[0].ip_filter[0]: "::/0" -> null
```

## 12. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${grafana}
```

