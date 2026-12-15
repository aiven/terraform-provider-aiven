---
name: tf-script-tests
description: Write acceptance tests as markdown scripts (`testdata/*.md`), or rewrite existing Go acceptance tests as scripts. Use when adding tests to a Plugin Framework resource, migrating `resource.Test` tests to scripts, recording or reviewing script outputs, or when a script's output doesn't repeat between runs.
allowed-tools: Read, Grep, Glob, Bash, Edit, Write, Agent
---

# Script Tests Skill

A script is a `testdata/*.md` file: Terraform steps against the real API, each followed by the plan,
API writes and state it printed. The outputs are recorded, then asserted on every run.

- The format is in the [`internal/acctest/script` package doc](../../../../internal/acctest/script/script.go):
  the source of truth for commands, flags, placeholders and output lines. Read it first.
- Recording and running: the [Script tests](../../../../CONTRIBUTING.md#script-tests) section of
  CONTRIBUTING.md.
- Examples: `internal/plugin/service/kafkatopic/testdata/` and
  `internal/plugin/service/grafana/testdata/`.

## One change per PR (read first)

Never change a resource and rewrite its tests in the same PR. Each PR keeps one side fixed, so the
side that didn't change proves the other:

1. **The migration PR keeps the tests.** A Plugin Framework migration (the `tf-resource-migration`
   skill) moves the existing tests only as far as they need to compile, without changing their
   steps or checks. Their passing proves the migration kept the behavior. New tests, e.g. the
   backward compatibility one, can go in.
2. **The test PR keeps the code.** Rewriting the tests as scripts comes after the migration merges,
   in its own PR, and changes no provider code. The scripts run against the same resource the old
   tests passed against, so their passing proves they cover it.

When a rewrite finds a bug, fix it in its own PR first, with a test that shows it, then record the
fixed behavior. A doubtful behavior is recorded as is and noted in the PR description or an
issue. A new resource gets scripts from the start (the `tf-resource-generator` skill).

## Writing a script

One Go test per package runs the scripts. A package whose resources live in a service creates one
shared service and passes its name in:

```go
func TestAccAivenMyResource(t *testing.T) {
    project := acc.ProjectName()
    service := acc.RandName("pg")
    ready := acc.CreateTestService(t, project, service, acc.WithServiceType("pg"))
    require.NoError(t, <-ready)

    script.RunDir(t, "testdata", script.Options{
        Vars: map[string]string{"project": project, "service": service},
        Mask: []string{"my_generated_id"}, // server-assigned IDs, printed as <masked-N>
    })
}
```

A service resource's scripts create their own services instead: see
`internal/plugin/service/grafana/script_test.go`.

````markdown
# `aiven_my_resource`: basic

Created, read back by the data source, updated in place and imported.

1. [Create](#1-create)
2. [Change the field](#2-change-the-field)
3. [Import it](#3-import-it)
4. [Destroy](#4-destroy)

## 1. Create

```console
$ terraform apply
```

```hcl
resource "aiven_my_resource" "foo" {
  project      = "${project}"
  service_name = "${service}"
  name         = "${name}"
  field        = "value1"
}

data "aiven_my_resource" "foo" {
  project      = aiven_my_resource.foo.project
  service_name = aiven_my_resource.foo.service_name
  name         = aiven_my_resource.foo.name
}
```

## 2. Change the field

```console
$ terraform apply
```

```diff
 resource "aiven_my_resource" "foo" {
   project      = "${project}"
   service_name = "${service}"
   name         = "${name}"
-  field        = "value1"
+  field        = "value2"
 }

 data "aiven_my_resource" "foo" {
   project      = aiven_my_resource.foo.project
   service_name = aiven_my_resource.foo.service_name
   name         = aiven_my_resource.foo.name
 }
```

## 3. Import it

```console
$ terraform import aiven_my_resource.foo
```

## 4. Destroy

```console
$ terraform destroy
```
````

Give each behavior its own script, named after it:

| Script | Steps |
|---|---|
| `basic.md` | Create with every field set, read back by the data source, import |
| `lifecycle.md` | An update in place, a change that forces a replacement, a change the plan rejects |
| `validation.md` | Plans that fail before any API call; a script that doesn't apply needs no destroy |
| `recreate_missing.md` | An `api DELETE` behind Terraform's back, then a plan that recreates the resource |
| `backward_compat.md` | An apply with `-provider=latest`, then with the current provider (see the migration skill) |

The scripts of one package run one after another in one process, as the provider keeps
singletons, and a script that creates a service waits for it. Prefer a few scripts with several
steps to many small ones.

Draft a script with the headings, commands and configs only: any step numbers, no contents, no
`diff output` blocks. Recording writes them. Then:

- Write the `error:` lines and `plan: no changes` by hand: they're matched, not recorded. Copy the
  error's own message, e.g. `Topic not found`, not a config line that Terraform prints with it. A
  plan without `plan: no changes` expects changes.
- Change the config with a `diff` block, so the step shows only what changes.
- Describe the behavior under the title. Add prose to a step only when its title doesn't explain
  the outcome, e.g. why the plan fails.
- Use placeholders, e.g. `${name}`, for every name: each gets a random value per run. For a value
  known only at apply, e.g. an unknown `count`, use a `terraform_data` resource, not
  `hashicorp/random`.
- Leave optional attributes unset in some resource, so the API's defaults are tested too. Replace
  a value the API picks with `<set>` in its recorded line, e.g. `maintenance_window_dow = <set>`
  or `uri = "<set>:443"`. It matches any non-empty text, including `""`, and recording keeps it.
- Don't set a service's version, e.g. `grafana_version` or `pg_version`, unless the step tests it,
  e.g. an upgrade. Services get updates: the API retires old versions and moves its default, e.g.
  next month. Record the default as `<set>`: two runs today agree on it, a run next month doesn't.
- Mask server-assigned IDs with `Mask`. Mask only the ID itself: a composite ID prints with the ID
  masked inside. Sensitive and write-only values print as `<sensitive>`, by the provider schema,
  so don't mask them. Use `-summary` for a config with `count`.

## Rewriting Go tests as scripts

1. **List what the old tests check.** Write a table of each test function and step with its
   checks, and the script and step that replace it. A check a script can't express stays in Go.
   Put the table in the PR description, so the reviewer sees nothing was dropped.
2. **Translate the steps:**

   | Go test | Script |
   |---|---|
   | `Config` with `TestCheckResourceAttr` checks | `terraform apply`: the recorded state asserts every value |
   | `TestCheckResourceAttrSet` | The value recorded, or `<set>` when the API picks it |
   | `PlanOnly` | `terraform plan`, with `plan: no changes` for an empty plan |
   | `ExpectNonEmptyPlan` after an apply | `-expect-changes` |
   | `ExpectError` | `error:` lines with the message itself |
   | `ImportState` | `terraform import ADDRESS [ID]`, which prints the imported state |
   | `ImportStateVerify` | Not asserted: compare the recorded import with the last apply's state, and list the attributes it lacks, like `ImportStateVerifyIgnore` did, in the step's prose. A `<set>` value can differ between the two, so keep the Go check if it covers one |
   | `PreConfig` that changes the resource through the API | An `api METHOD PATH [BODY]` step |
   | `ExternalProviders` with an old version | `-provider=VERSION` or `-provider=latest` |
   | `t.Setenv` for a step | `NAME=VALUE terraform apply` |
   | `acc.RandName`, `hashicorp/random` names | `${name}` placeholders |
   | `CheckDestroy` | `script.Options.CheckDestroy` |
   | A `TestCheckFunc` that reads the API | The state, if it shows the same value; otherwise keep the check in Go. `api:` lines show the writes, not what the API returns |

3. **Group the steps into scripts by behavior.** Merge tests that check the same behavior, e.g. two
   VPC tests into one script with both services. Each script creates its own resources.
4. **Keep Go tests only for what scripts can't express,** e.g. a mock client that injects API
   failures. Delete the Go tests the scripts replace in the same PR.
5. **Record, compare, review**, as below.

## Recording

```bash
# One process for the whole package: the scripts run one after another.
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkatopic task test-acc -- -run TestAccAivenKafkaTopic

# One process per script, in parallel, for scripts that create their own services.
tools/scripts/test-scripts.sh -update internal/plugin/service/grafana
tools/scripts/test-scripts.sh internal/plugin/service/grafana basic vpc
```

Both read `AIVEN_TOKEN` and `AIVEN_PROJECT_NAME` from the environment. Without `-update` or
`SCRIPT_UPDATE=1`, the test compares the outputs with the script, and a failure prints the changed
lines under their line in the script.
`tools/scripts/test-scripts.sh` runs the package's test function in each process: a shared
service would be created once per script, so use `task test-acc` for such a package.

## Making outputs repeat

Record, then compare: the second run must pass. A difference is a value that changes between runs:

| Changes between runs | Fix |
|---|---|
| A server-assigned ID | `Mask` the attribute: it prints as `<masked-N>`, also inside other values |
| A host name with a random shard | `Mask` the host attributes |
| A value the API picks for an unset attribute | `<set>` in its recorded line; don't set the attribute to pin it |
| A value that holds today but moves with the API's releases, e.g. a service's default version | `<set>`: record-then-compare doesn't catch it |
| A value that changes outside Terraform, e.g. a service's state after an update that doesn't wait | `Volatile`: prints `<set>` in every script, so it hides regressions; use it last |
| A service's many computed values | `Hide` the service type |

Edit a recorded output only to put `<set>` in it. A difference fixed by hand returns on the next
run, or hides a change in the provider.

## Reviewing the outputs

The recorded outputs are what the test asserts, so review them in the diff:

- An update plans `~ update`, not `-/+ replace`.
- Each step makes only the expected API writes, with the expected fields. A body longer than
  100 characters is in a collapsed `json` block after the output, its write marked `{…}`: open
  it. Only the current provider's Plugin Framework writes are recorded: a `-provider=` step's and
  an SDK resource's don't show.
- No version the API picks is recorded as a value, e.g. `grafana_version = "13"`: it fails at the
  next default. No config sets a version it doesn't test: it fails when the version is retired.
- An apply ends with an empty plan, or the step fails. `-expect-changes` is for the rare apply that
  can't, e.g. one that makes the resource unreadable.
- The first apply prints the whole state, the next ones only what changed since the last apply
  that succeeded, as a diff: `- version = "1"`, `+ version = "2"`. A config change shows its
  effect there; an unchanged resource prints nothing. `-state=full` prints an apply's whole
  state.

A recorded behavior that looks wrong, e.g. an update that writes fields that didn't change, is
handled as in [One change per PR](#one-change-per-pr-read-first): a bug gets its own PR, a doubt
a note.

`task test-unit` checks the format of every script without the API.

## Before pushing: no sensitive data

Scripts are public. Sensitive and write-only values print as `<sensitive>`, and names as
placeholders, but only the attributes the schema marks and the names the test knows: a credential
in an unmarked attribute, an API body or an error message is recorded as is. Search the scripts
before every push, with `AIVEN_TOKEN` and `AIVEN_PROJECT_NAME` set, and read every match:

```bash
dir=internal/plugin/service/PACKAGE/testdata # PACKAGE: the package you changed
# Credentials: keywords, keys, a URI with a password. A line with <sensitive> can hold another.
rg -n -i 'password|secret|token|api[_-]?key|private key|://[^/@ ]+:[^/@ ]+@' "$dir"
# The token and the project, which must not show; -l lists the files only.
rg -l -F -e "${AIVEN_TOKEN:?}" -e "${AIVEN_PROJECT_NAME:?}" "$dir"
# Names and hosts that missed a placeholder or a mask, emails, IP addresses.
rg -n -i 'test-acc-|aivencloud\.com|[a-z0-9._%+-]+@[a-z0-9-]+\.[a-z.]{2,}|\b([0-9]{1,3}\.){3}[0-9]{1,3}\b' "$dir"
```

Check each hit. A value from the config, e.g. `client_secret = "my_client_secret"` or a CIDR, is
fine; a value the API returned isn't. Fix a leak at its source and record again: `Mask` the
attribute or add a placeholder. A secret attribute that the schema doesn't mark sensitive is a
provider bug. A leak in a local commit is rewritten out of it before the push; a pushed one means
rotating the credential.

## Checklist

- [ ] The PR doesn't both change the resource and rewrite its existing tests
- [ ] Every old test step maps to a script step or a Go test that stays
- [ ] Recorded, then compared: the second run passed
- [ ] Only `error:` lines, `plan: no changes` and `<set>` are written by hand
- [ ] No service version is set or recorded as a value, unless the script tests it
- [ ] The search for sensitive data finds nothing the API returned
- [ ] Slow packages listed in `DefaultSlowTests` (`tools/test/matrix.go`)
- [ ] The PR's `/test` comment lists the package
