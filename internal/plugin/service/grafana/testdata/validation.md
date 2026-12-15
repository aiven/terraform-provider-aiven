# `aiven_grafana`: validation

Plans that fail before any API call.

1. [Duplicate tag keys](#1-duplicate-tag-keys)

## 1. Duplicate tag keys

```console
$ terraform plan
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

  tag {
    key   = "test"
    value = "val2"
  }
}
```

```diff output
error: tag keys should be unique, duplicate with the key: test
```

