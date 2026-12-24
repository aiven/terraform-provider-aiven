# Review guidelines

Rules for reviewers, human or AI. Check a finding against them before posting it.

## No guard against other clients

The provider guards races inside one process only: with `alreadyExists: conflict`, two Terraform
resources with the same identity conflict. It ignores other clients doing the same thing at the same time, e.g. another
Terraform run, the Console or the CLI creating the same topic. Calls take time, and caches and
eventual consistency hide changes, so such a race can't be detected reliably. See
[Design decisions](PROTOCORE.md#design-decisions).

Don't flag a race that needs another client to act between two calls of one operation, e.g.:

- Create reads the resource, finds nothing, then gets "already exists": it adopts the resource
  as its own, even if another client made it in between.
- The calls of Create after that 409, e.g. a password reset, change the adopted resource.
- An adopted resource is saved like a created one, also when the refresh after it fails.

Do flag a race between two `conflict` resources with the same identity in one configuration,
or one caused by the provider's own retry.

## Scripts record writes only

An acceptance test script, `testdata/*.md`, records the current provider's Plugin Framework writes only, see the
design decisions in the [`script` package doc](internal/acctest/script/script.go). Don't flag a missing read, e.g. the
`GET` of a service plan's specs during a create, a missing write of an SDK resource, or the order of the writes of
different resources.

## Scripts don't pin versions

Services get updates: the API retires old versions and moves its default, e.g. next month. Do flag a script that sets
a service's version, e.g. `grafana_version` or `pg_version`, without testing it, or records the default as a value,
e.g. `grafana_version = "13"`, instead of `<set>`. It passes today and fails at the next release.

## The changelog describes the upgrade

Users read a changelog entry as a change from the latest release. Do flag an entry for a change to something no release
has yet, e.g. a fix to a field added after the last tag: users never had the old behavior. See
[CONTRIBUTING.md — Changelog](CONTRIBUTING.md#changelog).
