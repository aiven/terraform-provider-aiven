# `aiven_grafana`: VPC

A service without `project_vpc_id` runs on the public internet, though the API would put it in the
cloud's default VPC. A service in a VPC moves out of it when `project_vpc_id` is removed
([#2242](https://github.com/aiven/terraform-provider-aiven/issues/2242)). Applies to every service
type, Grafana is the fastest to create.

A project has one VPC per cloud, so no other test may use this cloud.

1. [Create a VPC, a service in it and a service next to it](#1-create-a-vpc-a-service-in-it-and-a-service-next-to-it)
2. [Move the service out of the VPC](#2-move-the-service-out-of-the-vpc)
3. [Destroy](#3-destroy)

## 1. Create a VPC, a service in it and a service next to it

```console
$ terraform apply
```

```hcl
resource "aiven_project_vpc" "foo" {
  project      = "${project}"
  cloud_name   = "google-europe-west3"
  network_cidr = "192.168.1.0/24"
}

resource "aiven_grafana" "inside" {
  project                 = aiven_project_vpc.foo.project
  cloud_name              = aiven_project_vpc.foo.cloud_name
  project_vpc_id          = aiven_project_vpc.foo.id
  plan                    = "startup-1"
  service_name            = "${inside}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}

resource "aiven_grafana" "outside" {
  project                 = aiven_project_vpc.foo.project
  cloud_name              = aiven_project_vpc.foo.cloud_name
  plan                    = "startup-1"
  service_name            = "${outside}"
  maintenance_window_dow  = "monday"
  maintenance_window_time = "10:00:00"
}
```

```diff output
plan: + create aiven_grafana.inside
plan: + create aiven_grafana.outside
plan: + create aiven_project_vpc.foo
api: ServiceCreate POST /v1/project/${project}/service {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${inside}/tags {"tags":{}}
api: ServiceCreate POST /v1/project/${project}/service {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${outside}/tags {"tags":{}}
api: VpcCreate POST /v1/project/${project}/vpcs {"cloud_name":"google-europe-west3","network_cidr":"192.168.1.0/24","peering_connections":[]}
state: aiven_grafana.inside
  cloud_name = "google-europe-west3"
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
  id = "${project}/${inside}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  project_vpc_id = "${project}/<masked-3>"
  service_host = <masked-1>
  service_name = "${inside}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  termination_protection = "false"
state: aiven_grafana.outside
  cloud_name = "google-europe-west3"
  components.0.component = "grafana"
  components.0.connection_uri = "<masked-2>:443"
  components.0.host = <masked-2>
  components.0.port = "443"
  components.0.route = "dynamic"
  components.0.ssl = "true"
  components.0.usage = "primary"
  disk_space_cap = "10GiB"
  disk_space_default = "2GiB"
  disk_space_step = "1GiB"
  disk_space_used = "2GiB"
  grafana.0.uris.0 = <sensitive>
  id = "${project}/${outside}"
  maintenance_window_dow = "monday"
  maintenance_window_enabled = "true"
  maintenance_window_time = "10:00:00"
  plan = "startup-1"
  project = "${project}"
  service_host = <masked-2>
  service_name = "${outside}"
  service_password = <sensitive>
  service_port = "443"
  service_type = "grafana"
  service_uri = <sensitive>
  service_username = "avnadmin"
  state = <set>
  termination_protection = "false"
state: aiven_project_vpc.foo
  cloud_name = "google-europe-west3"
  id = "${project}/<masked-3>"
  network_cidr = "192.168.1.0/24"
  project = "${project}"
  project_vpc_id = <masked-3>
  state = "ACTIVE"
```

<details><summary><code>ServiceCreate POST /v1/project/${project}/service</code></summary>

```json
{
  "cloud": "google-europe-west3",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "project_vpc_id": "<masked-3>",
  "service_integrations": [],
  "service_name": "${inside}",
  "service_type": "grafana",
  "static_ips": [],
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {}
}
```

</details>

<details><summary><code>ServiceCreate POST /v1/project/${project}/service</code></summary>

```json
{
  "cloud": "google-europe-west3",
  "disk_space_mb": 2048,
  "maintenance": {
    "dow": "monday",
    "time": "10:00:00"
  },
  "plan": "startup-1",
  "project_vpc_id": null,
  "service_integrations": [],
  "service_name": "${outside}",
  "service_type": "grafana",
  "static_ips": [],
  "tech_emails": [],
  "termination_protection": false,
  "user_config": {}
}
```

</details>

## 2. Move the service out of the VPC

```console
$ terraform apply
```

```diff
 resource "aiven_project_vpc" "foo" {
   project      = "${project}"
   cloud_name   = "google-europe-west3"
   network_cidr = "192.168.1.0/24"
 }

 resource "aiven_grafana" "inside" {
   project                 = aiven_project_vpc.foo.project
   cloud_name              = aiven_project_vpc.foo.cloud_name
-  project_vpc_id          = aiven_project_vpc.foo.id
   plan                    = "startup-1"
   service_name            = "${inside}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"
 }

 resource "aiven_grafana" "outside" {
   project                 = aiven_project_vpc.foo.project
   cloud_name              = aiven_project_vpc.foo.cloud_name
   plan                    = "startup-1"
   service_name            = "${outside}"
   maintenance_window_dow  = "monday"
   maintenance_window_time = "10:00:00"
 }
```

```diff output
plan: ~ update aiven_grafana.inside
  components[0].component: "grafana" -> (known after apply)
  components[0].connection_uri: "<masked-1>:443" -> (known after apply)
  components[0].host: <masked-1> -> (known after apply)
  components[0].port: 443 -> (known after apply)
  components[0].privatelink_connection_id: "" -> (known after apply)
  components[0].route: "dynamic" -> (known after apply)
  components[0].ssl: true -> (known after apply)
  components[0].usage: "primary" -> (known after apply)
  disk_space_cap: "10GiB" -> (known after apply)
  disk_space_default: "2GiB" -> (known after apply)
  disk_space_step: "1GiB" -> (known after apply)
  disk_space_used: "2GiB" -> (known after apply)
  grafana[0].uris[0]: <sensitive> -> (known after apply)
  maintenance_window_enabled: true -> (known after apply)
  project_vpc_id: "${project}/<masked-3>" -> null
  service_host: <masked-1> -> (known after apply)
  service_password: <sensitive> -> (known after apply)
  service_port: 443 -> (known after apply)
  service_uri: <sensitive> -> (known after apply)
  service_username: "avnadmin" -> (known after apply)
  state: <set> -> (known after apply)
api: ServiceUpdate PUT /v1/project/${project}/service/${inside} {…}
api: ProjectServiceTagsReplace PUT /v1/project/${project}/service/${inside}/tags {"tags":{}}
state: aiven_grafana.inside
- project_vpc_id = "${project}/<masked-3>"
```

<details><summary><code>ServiceUpdate PUT /v1/project/${project}/service/${inside}</code></summary>

```json
{
  "cloud": "google-europe-west3",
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
  "user_config": {}
}
```

</details>

## 3. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceDelete DELETE /v1/project/${project}/service/${inside}
api: ServiceDelete DELETE /v1/project/${project}/service/${outside}
api: VpcDelete DELETE /v1/project/${project}/vpcs/<masked-3>
```
