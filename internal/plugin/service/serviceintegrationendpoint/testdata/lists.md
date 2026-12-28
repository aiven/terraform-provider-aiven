# `aiven_service_integration_endpoint`: a list of blocks

Datadog tags added, changed, moved and removed. The update sends the whole list, and a field left out
of an item gets the API default, unlike an option left out of the user config. The ids in the titles
are the rows of `internal/protocore/PLAN.md`.

1. [Create with two tags](#1-create-with-two-tags)
2. [I1: add a tag](#2-i1-add-a-tag)
3. [I3: remove an empty comment](#3-i3-remove-an-empty-comment)
4. [I2: remove a comment](#4-i2-remove-a-comment)
5. [I5: change another tag](#5-i5-change-another-tag)
6. [I6: move a tag](#6-i6-move-a-tag)
7. [I8: a comment unknown until apply](#7-i8-a-comment-unknown-until-apply)
8. [I9: a tag unknown until apply without its comment](#8-i9-a-tag-unknown-until-apply-without-its-comment)
9. [Add a comment behind Terraform's back](#9-add-a-comment-behind-terraforms-back)
10. [I13: plan with the added comment](#10-i13-plan-with-the-added-comment)
11. [B1: remove every tag](#11-b1-remove-every-tag)
12. [B1: change another option](#12-b1-change-another-option)
13. [Destroy](#13-destroy)

## 1. Create with two tags

```console
$ terraform apply
```

```hcl
resource "aiven_service_integration_endpoint" "foo" {
  project       = "${project}"
  endpoint_name = "${endpoint}"
  endpoint_type = "datadog"

  datadog_user_config {
    datadog_api_key = "11111111222233334444555555555555"

    datadog_tags {
      tag     = "env:a"
      comment = "one"
    }

    datadog_tags {
      tag     = "env:b"
      comment = "two"
    }
  }
}

data "aiven_service_integration_endpoint" "foo" {
  project       = aiven_service_integration_endpoint.foo.project
  endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
}
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: + create aiven_service_integration_endpoint.foo
api: ServiceIntegrationEndpointCreate POST /v1/project/${project}/integration_endpoint {…}
state: aiven_service_integration_endpoint.foo
  datadog_user_config.0.datadog_api_key = <sensitive>
  datadog_user_config.0.datadog_tags.0.comment = "one"
  datadog_user_config.0.datadog_tags.0.tag = "env:a"
  datadog_user_config.0.datadog_tags.1.comment = "two"
  datadog_user_config.0.datadog_tags.1.tag = "env:b"
  endpoint_id = <masked-1>
  endpoint_name = "${endpoint}"
  endpoint_type = "datadog"
  id = "${project}/<masked-1>"
  project = "${project}"
state: data.aiven_service_integration_endpoint.foo
  datadog_user_config.0.datadog_api_key = <sensitive>
  datadog_user_config.0.datadog_tags.0.comment = "one"
  datadog_user_config.0.datadog_tags.0.tag = "env:a"
  datadog_user_config.0.datadog_tags.1.comment = "two"
  datadog_user_config.0.datadog_tags.1.tag = "env:b"
  endpoint_id = <masked-1>
  endpoint_name = "${endpoint}"
  endpoint_type = "datadog"
  id = "${project}/<masked-1>"
  project = "${project}"
```

<details><summary><code>ServiceIntegrationEndpointCreate POST /v1/project/${project}/integration_endpoint</code></summary>

```json
{
  "endpoint_name": "${endpoint}",
  "endpoint_type": "datadog",
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "comment": "one",
        "tag": "env:a"
      },
      {
        "comment": "two",
        "tag": "env:b"
      }
    ]
  }
}
```

</details>

## 2. I1: add a tag

Its comment is an explicit zero.

```console
$ terraform apply
```

```diff
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
       tag     = "env:a"
       comment = "one"
     }

     datadog_tags {
       tag     = "env:b"
       comment = "two"
     }
+
+    datadog_tags {
+      tag     = "env:c"
+      comment = ""
+    }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[2].comment: null -> ""
  datadog_user_config[0].datadog_tags[2].tag: null -> "env:c"
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
+ datadog_user_config.0.datadog_tags.2.tag = "env:c"
state: data.aiven_service_integration_endpoint.foo
+ datadog_user_config.0.datadog_tags.2.tag = "env:c"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "comment": "one",
        "tag": "env:a"
      },
      {
        "comment": "two",
        "tag": "env:b"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 3. I3: remove an empty comment

The state has a zero, which stays.

```console
$ terraform plan
```

```diff
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
       tag     = "env:a"
       comment = "one"
     }

     datadog_tags {
       tag     = "env:b"
       comment = "two"
     }

     datadog_tags {
-      tag     = "env:c"
-      comment = ""
+      tag = "env:c"
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: no changes
```

## 4. I2: remove a comment

The update sends the tag without it, which clears it.

```console
$ terraform apply
```

```diff
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
-      tag     = "env:a"
-      comment = "one"
+      tag = "env:a"
     }

     datadog_tags {
       tag     = "env:b"
       comment = "two"
     }

     datadog_tags {
       tag     = "env:c"
       comment = ""
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[0].comment: "one" -> (known after apply)
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "one"
state: data.aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "one"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "tag": "env:a"
      },
      {
        "comment": "two",
        "tag": "env:b"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 5. I5: change another tag

The first and the last tags stay as they are.

```console
$ terraform apply
```

```diff
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
       tag = "env:a"
     }

     datadog_tags {
       tag     = "env:b"
-      comment = "two"
+      comment = "changed"
     }

     datadog_tags {
       tag     = "env:c"
       comment = ""
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[1].comment: "two" -> "changed"
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.1.comment = "two"
+ datadog_user_config.0.datadog_tags.1.comment = "changed"
state: data.aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.1.comment = "two"
+ datadog_user_config.0.datadog_tags.1.comment = "changed"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "tag": "env:a"
      },
      {
        "comment": "changed",
        "tag": "env:b"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 6. I6: move a tag

Each tag keeps its own comment, as a tag is matched by its name.

```console
$ terraform apply
```

```diff
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
-      tag = "env:a"
+      tag     = "env:b"
+      comment = "changed"
     }

     datadog_tags {
-      tag     = "env:b"
-      comment = "changed"
+      tag = "env:a"
     }

     datadog_tags {
       tag     = "env:c"
       comment = ""
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[0].comment: null -> "changed"
  datadog_user_config[0].datadog_tags[0].tag: "env:a" -> "env:b"
  datadog_user_config[0].datadog_tags[1].comment: "changed" -> null
  datadog_user_config[0].datadog_tags[1].tag: "env:b" -> "env:a"
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
+ datadog_user_config.0.datadog_tags.0.comment = "changed"
- datadog_user_config.0.datadog_tags.0.tag = "env:a"
+ datadog_user_config.0.datadog_tags.0.tag = "env:b"
- datadog_user_config.0.datadog_tags.1.comment = "changed"
- datadog_user_config.0.datadog_tags.1.tag = "env:b"
+ datadog_user_config.0.datadog_tags.1.tag = "env:a"
state: data.aiven_service_integration_endpoint.foo
+ datadog_user_config.0.datadog_tags.0.comment = "changed"
- datadog_user_config.0.datadog_tags.0.tag = "env:a"
+ datadog_user_config.0.datadog_tags.0.tag = "env:b"
- datadog_user_config.0.datadog_tags.1.comment = "changed"
- datadog_user_config.0.datadog_tags.1.tag = "env:b"
+ datadog_user_config.0.datadog_tags.1.tag = "env:a"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "comment": "changed",
        "tag": "env:b"
      },
      {
        "tag": "env:a"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 7. I8: a comment unknown until apply

```console
$ terraform apply
```

```diff
+resource "terraform_data" "comment" {
+  input = "from another resource"
+}
+
 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
       tag     = "env:b"
-      comment = "changed"
+      comment = terraform_data.comment.output
     }

     datadog_tags {
       tag = "env:a"
     }

     datadog_tags {
       tag     = "env:c"
       comment = ""
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[0].comment: "changed" -> (known after apply)
plan: + create terraform_data.comment
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "changed"
+ datadog_user_config.0.datadog_tags.0.comment = "from another resource"
state: data.aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "changed"
+ datadog_user_config.0.datadog_tags.0.comment = "from another resource"
state: terraform_data.comment
  id = <set>
  input = "from another resource"
  output = "from another resource"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "comment": "from another resource",
        "tag": "env:b"
      },
      {
        "tag": "env:a"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 8. I9: a tag unknown until apply without its comment

The plan can't tell which tag it is, so the removed comment is unknown too. The update clears it.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "comment" {
   input = "from another resource"
+}
+
+resource "terraform_data" "tag" {
+  input = "env:b"
 }

 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"

     datadog_tags {
-      tag     = "env:b"
-      comment = terraform_data.comment.output
+      tag = terraform_data.tag.output
     }

     datadog_tags {
       tag = "env:a"
     }

     datadog_tags {
       tag     = "env:c"
       comment = ""
     }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[0].comment: "from another resource" -> (known after apply)
  datadog_user_config[0].datadog_tags[0].tag: "env:b" -> (known after apply)
plan: + create terraform_data.tag
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "from another resource"
state: data.aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.comment = "from another resource"
state: terraform_data.tag
  id = <set>
  input = "env:b"
  output = "env:b"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "datadog_tags": [
      {
        "tag": "env:b"
      },
      {
        "tag": "env:a"
      },
      {
        "comment": "",
        "tag": "env:c"
      }
    ]
  }
}
```

</details>

## 9. Add a comment behind Terraform's back

`env:a` has no comment in the config and in the state.

```console
$ api PUT /v1/project/${project}/integration_endpoint/${aiven_service_integration_endpoint.foo.endpoint_id}?include_secrets=true {"user_config": {"datadog_api_key": "11111111222233334444555555555555", "datadog_tags": [{"tag": "env:b"}, {"tag": "env:a", "comment": "added outside"}, {"tag": "env:c", "comment": ""}]}}
```

## 10. I13: plan with the added comment

A list item keeps only the fields the state has, so the comment doesn't show.

```console
$ terraform plan
```

```diff output
plan: no changes
```

## 11. B1: remove every tag

The state drops them without an API call. The data source shows that the API keeps them.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "comment" {
   input = "from another resource"
 }

 resource "terraform_data" "tag" {
   input = "env:b"
 }

 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
     datadog_api_key = "11111111222233334444555555555555"
-
-    datadog_tags {
-      tag = terraform_data.tag.output
-    }
-
-    datadog_tags {
-      tag = "env:a"
-    }
-
-    datadog_tags {
-      tag     = "env:c"
-      comment = ""
-    }
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].datadog_tags[0].tag: "env:b" -> null
  datadog_user_config[0].datadog_tags[1].tag: "env:a" -> null
  datadog_user_config[0].datadog_tags[2].comment: "" -> null
  datadog_user_config[0].datadog_tags[2].tag: "env:c" -> null
state: aiven_service_integration_endpoint.foo
- datadog_user_config.0.datadog_tags.0.tag = "env:b"
- datadog_user_config.0.datadog_tags.1.tag = "env:a"
- datadog_user_config.0.datadog_tags.2.tag = "env:c"
state: data.aiven_service_integration_endpoint.foo
+ datadog_user_config.0.datadog_tags.1.comment = "added outside"
```

## 12. B1: change another option

The update doesn't send the tags, and the API keeps them.

```console
$ terraform apply
```

```diff
 resource "terraform_data" "comment" {
   input = "from another resource"
 }

 resource "terraform_data" "tag" {
   input = "env:b"
 }

 resource "aiven_service_integration_endpoint" "foo" {
   project       = "${project}"
   endpoint_name = "${endpoint}"
   endpoint_type = "datadog"

   datadog_user_config {
-    datadog_api_key = "11111111222233334444555555555555"
+    datadog_api_key        = "11111111222233334444555555555555"
+    max_partition_contexts = 32000
   }
 }

 data "aiven_service_integration_endpoint" "foo" {
   project       = aiven_service_integration_endpoint.foo.project
   endpoint_name = aiven_service_integration_endpoint.foo.endpoint_name
 }
```

```diff output
plan: <= read data.aiven_service_integration_endpoint.foo
plan: ~ update aiven_service_integration_endpoint.foo
  datadog_user_config[0].max_partition_contexts: null -> 32000
api: ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/<masked-1> {…}
state: aiven_service_integration_endpoint.foo
+ datadog_user_config.0.max_partition_contexts = "32000"
state: data.aiven_service_integration_endpoint.foo
+ datadog_user_config.0.max_partition_contexts = "32000"
```

<details><summary><code>ServiceIntegrationEndpointUpdate PUT /v1/project/${project}/integration_endpoint/&lt;masked-1&gt;</code></summary>

```json
{
  "user_config": {
    "datadog_api_key": "11111111222233334444555555555555",
    "max_partition_contexts": 32000
  }
}
```

</details>

## 13. Destroy

```console
$ terraform destroy
```

```diff output
api: ServiceIntegrationEndpointDelete DELETE /v1/project/${project}/integration_endpoint/<masked-1>
```
