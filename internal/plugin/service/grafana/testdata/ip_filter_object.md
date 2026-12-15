# `aiven_grafana`: IP filter objects

Objects from dynamic blocks, added, removed and reordered. Removing every object clears the IP
filter, which blocks all traffic, so it requires `AIVEN_ALLOW_IP_FILTER_PURGE`.

1. [Create with blocks unknown in the plan](#1-create-with-blocks-unknown-in-the-plan)
2. [Replace them with one network](#2-replace-them-with-one-network)
3. [Add two networks](#3-add-two-networks)
4. [Remove one](#4-remove-one)
5. [Reorder them](#5-reorder-them)
6. [Remove every network](#6-remove-every-network)
7. [Remove every network with the purge allowed](#7-remove-every-network-with-the-purge-allowed)
8. [Destroy](#8-destroy)

## 1. Create with blocks unknown in the plan

The blocks' count is known after apply only, which must not panic.

```console
$ terraform apply
```

```hcl
resource "terraform_data" "count" {
  input = 5
}

resource "aiven_grafana" "foo" {
  project                 = "${project}"
  cloud_name              = "google-europe-west1"
  plan                    = "startup-1"
  service_name            = "${grafana}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"

  grafana_user_config {
    dynamic "ip_filter_object" {
      for_each = range(terraform_data.count.output)
      content {
        description = "my 192.168.${ip_filter_object.value}.0/24"
        network     = "192.168.${ip_filter_object.value}.0/24"
      }
    }

    dynamic "public_access" {
      for_each = terraform_data.count.output > 0 ? [1] : []
      content {
        grafana = true
      }
    }
  }
}
```

```diff output
plan: + create aiven_grafana.foo
plan: + create terraform_data.count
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
  grafana_user_config.0.ip_filter_object.0.description = "my 192.168.0.0/24"
  grafana_user_config.0.ip_filter_object.0.network = "192.168.0.0/24"
  grafana_user_config.0.ip_filter_object.1.description = "my 192.168.1.0/24"
  grafana_user_config.0.ip_filter_object.1.network = "192.168.1.0/24"
  grafana_user_config.0.ip_filter_object.2.description = "my 192.168.2.0/24"
  grafana_user_config.0.ip_filter_object.2.network = "192.168.2.0/24"
  grafana_user_config.0.ip_filter_object.3.description = "my 192.168.3.0/24"
  grafana_user_config.0.ip_filter_object.3.network = "192.168.3.0/24"
  grafana_user_config.0.ip_filter_object.4.description = "my 192.168.4.0/24"
  grafana_user_config.0.ip_filter_object.4.network = "192.168.4.0/24"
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
state: terraform_data.count
  id = <set>
  input = "5"
  output = "5"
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
      {
        "description": "my 192.168.0.0/24",
        "network": "192.168.0.0/24"
      },
      {
        "description": "my 192.168.1.0/24",
        "network": "192.168.1.0/24"
      },
      {
        "description": "my 192.168.2.0/24",
        "network": "192.168.2.0/24"
      },
      {
        "description": "my 192.168.3.0/24",
        "network": "192.168.3.0/24"
      },
      {
        "description": "my 192.168.4.0/24",
        "network": "192.168.4.0/24"
      }
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 2. Replace them with one network

```console
$ terraform apply
```

```diff
-resource "terraform_data" "count" {
-  input = 5
+locals {
+  networks = ["10.0.0.0/8"]
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
-      for_each = range(terraform_data.count.output)
+      for_each = local.networks
       content {
-        description = "my 192.168.${ip_filter_object.value}.0/24"
-        network     = "192.168.${ip_filter_object.value}.0/24"
+        description = "my ${ip_filter_object.value}"
+        network     = ip_filter_object.value
       }
     }

-    dynamic "public_access" {
-      for_each = terraform_data.count.output > 0 ? [1] : []
-      content {
-        grafana = true
-      }
+    public_access {
+      grafana = true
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
  grafana_user_config[0].ip_filter_object[0].description: "my 192.168.0.0/24" -> "my 10.0.0.0/8"
  grafana_user_config[0].ip_filter_object[0].network: "192.168.0.0/24" -> "10.0.0.0/8"
  grafana_user_config[0].ip_filter_object[1].description: "my 192.168.1.0/24" -> null
  grafana_user_config[0].ip_filter_object[1].network: "192.168.1.0/24" -> null
  grafana_user_config[0].ip_filter_object[2].description: "my 192.168.2.0/24" -> null
  grafana_user_config[0].ip_filter_object[2].network: "192.168.2.0/24" -> null
  grafana_user_config[0].ip_filter_object[3].description: "my 192.168.3.0/24" -> null
  grafana_user_config[0].ip_filter_object[3].network: "192.168.3.0/24" -> null
  grafana_user_config[0].ip_filter_object[4].description: "my 192.168.4.0/24" -> null
  grafana_user_config[0].ip_filter_object[4].network: "192.168.4.0/24" -> null
  state: <set> -> (known after apply)
plan: - delete terraform_data.count
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter_object.0.description = "my 192.168.0.0/24"
+ grafana_user_config.0.ip_filter_object.0.description = "my 10.0.0.0/8"
- grafana_user_config.0.ip_filter_object.0.network = "192.168.0.0/24"
+ grafana_user_config.0.ip_filter_object.0.network = "10.0.0.0/8"
- grafana_user_config.0.ip_filter_object.1.description = "my 192.168.1.0/24"
- grafana_user_config.0.ip_filter_object.1.network = "192.168.1.0/24"
- grafana_user_config.0.ip_filter_object.2.description = "my 192.168.2.0/24"
- grafana_user_config.0.ip_filter_object.2.network = "192.168.2.0/24"
- grafana_user_config.0.ip_filter_object.3.description = "my 192.168.3.0/24"
- grafana_user_config.0.ip_filter_object.3.network = "192.168.3.0/24"
- grafana_user_config.0.ip_filter_object.4.description = "my 192.168.4.0/24"
- grafana_user_config.0.ip_filter_object.4.network = "192.168.4.0/24"
state: - terraform_data.count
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
        "description": "my 10.0.0.0/8",
        "network": "10.0.0.0/8"
      }
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 3. Add two networks

```console
$ terraform apply
```

```diff
 locals {
-  networks = ["10.0.0.0/8"]
+  networks = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
       for_each = local.networks
       content {
         description = "my ${ip_filter_object.value}"
         network     = ip_filter_object.value
       }
     }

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
  grafana_user_config[0].ip_filter_object[1].description: null -> "my 172.16.0.0/12"
  grafana_user_config[0].ip_filter_object[1].network: null -> "172.16.0.0/12"
  grafana_user_config[0].ip_filter_object[2].description: null -> "my 192.168.0.0/16"
  grafana_user_config[0].ip_filter_object[2].network: null -> "192.168.0.0/16"
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
+ grafana_user_config.0.ip_filter_object.1.description = "my 172.16.0.0/12"
+ grafana_user_config.0.ip_filter_object.1.network = "172.16.0.0/12"
+ grafana_user_config.0.ip_filter_object.2.description = "my 192.168.0.0/16"
+ grafana_user_config.0.ip_filter_object.2.network = "192.168.0.0/16"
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
        "description": "my 10.0.0.0/8",
        "network": "10.0.0.0/8"
      },
      {
        "description": "my 172.16.0.0/12",
        "network": "172.16.0.0/12"
      },
      {
        "description": "my 192.168.0.0/16",
        "network": "192.168.0.0/16"
      }
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 4. Remove one

```console
$ terraform apply
```

```diff
 locals {
-  networks = ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"]
+  networks = ["10.0.0.0/8", "192.168.0.0/16"]
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
       for_each = local.networks
       content {
         description = "my ${ip_filter_object.value}"
         network     = ip_filter_object.value
       }
     }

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
  grafana_user_config[0].ip_filter_object[1].description: "my 172.16.0.0/12" -> "my 192.168.0.0/16"
  grafana_user_config[0].ip_filter_object[1].network: "172.16.0.0/12" -> "192.168.0.0/16"
  grafana_user_config[0].ip_filter_object[2].description: "my 192.168.0.0/16" -> null
  grafana_user_config[0].ip_filter_object[2].network: "192.168.0.0/16" -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter_object.1.description = "my 172.16.0.0/12"
+ grafana_user_config.0.ip_filter_object.1.description = "my 192.168.0.0/16"
- grafana_user_config.0.ip_filter_object.1.network = "172.16.0.0/12"
+ grafana_user_config.0.ip_filter_object.1.network = "192.168.0.0/16"
- grafana_user_config.0.ip_filter_object.2.description = "my 192.168.0.0/16"
- grafana_user_config.0.ip_filter_object.2.network = "192.168.0.0/16"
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
        "description": "my 10.0.0.0/8",
        "network": "10.0.0.0/8"
      },
      {
        "description": "my 192.168.0.0/16",
        "network": "192.168.0.0/16"
      }
    ],
    "public_access": {
      "grafana": true
    }
  }
}
```

</details>

## 5. Reorder them

The objects are a set, so their order doesn't matter.

```console
$ terraform plan
```

```diff
 locals {
-  networks = ["10.0.0.0/8", "192.168.0.0/16"]
+  networks = ["192.168.0.0/16", "10.0.0.0/8"]
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
       for_each = local.networks
       content {
         description = "my ${ip_filter_object.value}"
         network     = ip_filter_object.value
       }
     }

     public_access {
       grafana = true
     }
   }
 }
```

```diff output
plan: no changes
```

## 6. Remove every network

```console
$ terraform apply
```

```diff
 locals {
-  networks = ["10.0.0.0/8", "192.168.0.0/16"]
+  networks = []
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
       for_each = local.networks
       content {
         description = "my ${ip_filter_object.value}"
         network     = ip_filter_object.value
       }
     }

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
  grafana_user_config[0].ip_filter_object[0].description: "my 10.0.0.0/8" -> null
  grafana_user_config[0].ip_filter_object[0].network: "10.0.0.0/8" -> null
  grafana_user_config[0].ip_filter_object[1].description: "my 192.168.0.0/16" -> null
  grafana_user_config[0].ip_filter_object[1].network: "192.168.0.0/16" -> null
  state: <set> -> (known after apply)
error: ip_filter list is empty, but AIVEN_ALLOW_IP_FILTER_PURGE is not set
```

## 7. Remove every network with the purge allowed

The data source shows the API cleared the IP filter.

```console
$ AIVEN_ALLOW_IP_FILTER_PURGE=1 terraform apply
```

```diff
 locals {
-  networks = ["10.0.0.0/8", "192.168.0.0/16"]
+  networks = []
 }

 resource "aiven_grafana" "foo" {
   project                 = "${project}"
   cloud_name              = "google-europe-west1"
   plan                    = "startup-1"
   service_name            = "${grafana}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"

   grafana_user_config {
     dynamic "ip_filter_object" {
       for_each = local.networks
       content {
         description = "my ${ip_filter_object.value}"
         network     = ip_filter_object.value
       }
     }

     public_access {
       grafana = true
     }
   }
 }
+
+data "aiven_grafana" "foo" {
+  project      = aiven_grafana.foo.project
+  service_name = aiven_grafana.foo.service_name
+}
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
  grafana_user_config[0].ip_filter_object[0].description: "my 10.0.0.0/8" -> null
  grafana_user_config[0].ip_filter_object[0].network: "10.0.0.0/8" -> null
  grafana_user_config[0].ip_filter_object[1].description: "my 192.168.0.0/16" -> null
  grafana_user_config[0].ip_filter_object[1].network: "192.168.0.0/16" -> null
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${grafana} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${grafana}/tags {"tags":{}}
state: aiven_grafana.foo
- grafana_user_config.0.ip_filter_object.0.description = "my 10.0.0.0/8"
- grafana_user_config.0.ip_filter_object.0.network = "10.0.0.0/8"
- grafana_user_config.0.ip_filter_object.1.description = "my 192.168.0.0/16"
- grafana_user_config.0.ip_filter_object.1.network = "192.168.0.0/16"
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
  grafana_user_config.0.grafana_version = <set>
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
    "ip_filter": [],
    "public_access": {
      "grafana": true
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
