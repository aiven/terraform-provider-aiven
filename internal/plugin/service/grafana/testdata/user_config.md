# `aiven_grafana`: user config

Options changed, removed and added back. The resource keeps the configured options only: removing
one sends nothing, so the API keeps it, as the data source shows. Removing the IP filter sends an
empty one instead, which clears it.

1. [Create](#1-create)
2. [Set an IP filter and turn off public access](#2-set-an-ip-filter-and-turn-off-public-access)
3. [Remove the IP filter and public access](#3-remove-the-ip-filter-and-public-access)
4. [Set the IP filter only](#4-set-the-ip-filter-only)
5. [Remove the user config](#5-remove-the-user-config)
6. [Set GitHub auth with three teams](#6-set-github-auth-with-three-teams)
7. [Keep one team](#7-keep-one-team)
8. [Destroy](#8-destroy)

## 1. Create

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

data "aiven_grafana" "foo" {
  project      = aiven_grafana.foo.project
  service_name = aiven_grafana.foo.service_name
}
```

```diff output
plan: <= read data.aiven_grafana.foo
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

## 2. Set an IP filter and turn off public access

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
+    ip_filter        = ["127.0.0.1/32", "10.13.37.0/24"]

     public_access {
-      grafana = true
+      grafana = false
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
  grafana_user_config[0].ip_filter[0]: null -> "10.13.37.0/24"
  grafana_user_config[0].ip_filter[1]: null -> "127.0.0.1/32"
  grafana_user_config[0].public_access[0].grafana: true -> false
  maintenance_window_enabled: true -> (known after apply)
  service_host: <masked-1> -> (known after apply)
  service_password: <sensitive> -> (known after apply)
  service_port: 443 -> (known after apply)
  service_uri: <sensitive> -> (known after apply)
  service_username: "avnadmin" -> (known after apply)
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- components.1.component = "grafana"
- components.1.connection_uri = "<masked-2>:443"
- components.1.host = <masked-2>
- components.1.port = "443"
- components.1.route = "public"
- components.1.ssl = "true"
- components.1.usage = "primary"
+ grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
+ grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
- grafana_user_config.0.public_access.0.grafana = "true"
+ grafana_user_config.0.public_access.0.grafana = "false"
state: data.aiven_grafana.foo
- components.1.component = "grafana"
- components.1.connection_uri = "<masked-2>:443"
- components.1.host = <masked-2>
- components.1.port = "443"
- components.1.route = "public"
- components.1.ssl = "true"
- components.1.usage = "primary"
- grafana_user_config.0.ip_filter.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter.1 = "::/0"
+ grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
- grafana_user_config.0.ip_filter_object.0.network = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter_object.0.network = "10.13.37.0/24"
- grafana_user_config.0.ip_filter_object.1.network = "::/0"
+ grafana_user_config.0.ip_filter_object.1.network = "127.0.0.1/32"
- grafana_user_config.0.ip_filter_string.0 = "0.0.0.0/0"
+ grafana_user_config.0.ip_filter_string.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter_string.1 = "::/0"
+ grafana_user_config.0.ip_filter_string.1 = "127.0.0.1/32"
- grafana_user_config.0.public_access.0.grafana = "true"
+ grafana_user_config.0.public_access.0.grafana = "false"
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
      "10.13.37.0/24",
      "127.0.0.1/32"
    ],
    "public_access": {
      "grafana": false
    }
  }
}
```

</details>

## 3. Remove the IP filter and public access

Removing the IP filter sends an empty one, which blocks all traffic, so it requires
`AIVEN_ALLOW_IP_FILTER_PURGE`.

```console
$ AIVEN_ALLOW_IP_FILTER_PURGE=1 terraform apply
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
-    ip_filter        = ["127.0.0.1/32", "10.13.37.0/24"]
-
-    public_access {
-      grafana = false
-    }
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
  grafana_user_config[0].ip_filter[0]: "10.13.37.0/24" -> null
  grafana_user_config[0].ip_filter[1]: "127.0.0.1/32" -> null
  grafana_user_config[0].public_access[0].grafana: false -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
- grafana_user_config.0.public_access.0.grafana = "false"
state: data.aiven_grafana.foo
- grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
- grafana_user_config.0.ip_filter_object.0.network = "10.13.37.0/24"
- grafana_user_config.0.ip_filter_object.1.network = "127.0.0.1/32"
- grafana_user_config.0.ip_filter_string.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter_string.1 = "127.0.0.1/32"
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
    "ip_filter": []
  }
}
```

</details>

## 4. Set the IP filter only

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
-    alerting_enabled = true
+    ip_filter = ["10.13.37.0/24", "127.0.0.1/32"]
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
  grafana_user_config[0].ip_filter[0]: null -> "10.13.37.0/24"
  grafana_user_config[0].ip_filter[1]: null -> "127.0.0.1/32"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
+ grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
+ grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
state: data.aiven_grafana.foo
+ grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
+ grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
+ grafana_user_config.0.ip_filter_object.0.network = "10.13.37.0/24"
+ grafana_user_config.0.ip_filter_object.1.network = "127.0.0.1/32"
+ grafana_user_config.0.ip_filter_string.0 = "10.13.37.0/24"
+ grafana_user_config.0.ip_filter_string.1 = "127.0.0.1/32"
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
      "10.13.37.0/24",
      "127.0.0.1/32"
    ]
  }
}
```

</details>

## 5. Remove the user config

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
-
-  grafana_user_config {
-    ip_filter = ["10.13.37.0/24", "127.0.0.1/32"]
-  }
 }

 data "aiven_grafana" "foo" {
   project      = aiven_grafana.foo.project
   service_name = aiven_grafana.foo.service_name
 }
```

```diff output
plan: <= read data.aiven_grafana.foo
plan: ~ update aiven_grafana.foo
  grafana_user_config[0].alerting_enabled: true -> null
  grafana_user_config[0].ip_filter[0]: "10.13.37.0/24" -> null
  grafana_user_config[0].ip_filter[1]: "127.0.0.1/32" -> null
  state: <set> -> (known after apply)
state: aiven_grafana.foo
- grafana_user_config.0.alerting_enabled = "true"
- grafana_user_config.0.ip_filter.0 = "10.13.37.0/24"
- grafana_user_config.0.ip_filter.1 = "127.0.0.1/32"
```

## 6. Set GitHub auth with three teams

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
+
+  grafana_user_config {
+    auth_github {
+      client_id     = "my_client_id"
+      client_secret = "my_client_secret"
+      team_ids      = [100, 101, 111]
+    }
+  }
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
  grafana_user_config[0].auth_github[0].client_id: null -> "my_client_id"
  grafana_user_config[0].auth_github[0].client_secret: null -> <sensitive>
  grafana_user_config[0].auth_github[0].team_ids[0]: null -> 100
  grafana_user_config[0].auth_github[0].team_ids[1]: null -> 101
  grafana_user_config[0].auth_github[0].team_ids[2]: null -> 111
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
+ grafana_user_config.0.auth_github.0.client_id = "my_client_id"
+ grafana_user_config.0.auth_github.0.client_secret = <sensitive>
+ grafana_user_config.0.auth_github.0.team_ids.0 = "100"
+ grafana_user_config.0.auth_github.0.team_ids.1 = "101"
+ grafana_user_config.0.auth_github.0.team_ids.2 = "111"
state: data.aiven_grafana.foo
+ grafana_user_config.0.auth_github.0.client_id = "my_client_id"
+ grafana_user_config.0.auth_github.0.client_secret = <sensitive>
+ grafana_user_config.0.auth_github.0.team_ids.0 = "100"
+ grafana_user_config.0.auth_github.0.team_ids.1 = "101"
+ grafana_user_config.0.auth_github.0.team_ids.2 = "111"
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
    "auth_github": {
      "client_id": "my_client_id",
      "client_secret": "<sensitive>",
      "team_ids": [
        100,
        101,
        111
      ]
    }
  }
}
```

</details>

## 7. Keep one team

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
     auth_github {
       client_id     = "my_client_id"
       client_secret = "my_client_secret"
-      team_ids      = [100, 101, 111]
+      team_ids      = [111]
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
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  grafana_user_config[0].auth_github[0].team_ids[0]: 100 -> 111
  grafana_user_config[0].auth_github[0].team_ids[1]: 101 -> null
  grafana_user_config[0].auth_github[0].team_ids[2]: 111 -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.auth_github.0.team_ids.0 = "100"
+ grafana_user_config.0.auth_github.0.team_ids.0 = "111"
- grafana_user_config.0.auth_github.0.team_ids.1 = "101"
- grafana_user_config.0.auth_github.0.team_ids.2 = "111"
state: data.aiven_grafana.foo
- grafana_user_config.0.auth_github.0.team_ids.0 = "100"
+ grafana_user_config.0.auth_github.0.team_ids.0 = "111"
- grafana_user_config.0.auth_github.0.team_ids.1 = "101"
- grafana_user_config.0.auth_github.0.team_ids.2 = "111"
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
    "auth_github": {
      "client_id": "my_client_id",
      "client_secret": "<sensitive>",
      "team_ids": [
        111
      ]
    }
  }
}
```

</details>

## 8. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${grafana}
```

