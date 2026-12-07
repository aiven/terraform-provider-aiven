# Syntax

Every kind of step.

1. [Create](#1-create)
2. [A rejected change](#2-a-rejected-change)
3. [A diff of the last applied config](#3-a-diff-of-the-last-applied-config)
4. [Delete behind Terraform's back](#4-delete-behind-terraforms-back)
5. [Plan the last config](#5-plan-the-last-config)
6. [Import](#6-import)
7. [Destroy](#7-destroy)

## 1. Create

```console
$ terraform apply
```

```hcl
resource "aiven_x" "x" {
  policy = <<EOF
{"a": 1}
EOF
}
```

```diff output
plan: + create aiven_x.x
```

## 2. A rejected change

```console
$ terraform apply
```

```diff
 resource "aiven_x" "x" {
   policy = <<EOF
-{"a": 1}
+{"a": -1}
 EOF
 }
```

```diff output
error: a policy must be positive
```

## 3. A diff of the last applied config

The diff takes the last config that applied, not the rejected one.

```console
$ terraform apply
```

```diff
 resource "aiven_x" "x" {
   policy = <<EOF
-{"a": 1}
+{"a": 2}
 EOF
 }
```

## 4. Delete behind Terraform's back

```console
$ api DELETE /v1/x
```

## 5. Plan the last config

```console
$ terraform plan
```

```diff output
plan: + create aiven_x.x
```

## 6. Import

```console
$ terraform import aiven_x.x ${project}/x
```

## 7. Destroy

```console
$ terraform destroy
```
